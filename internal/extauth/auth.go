// Package extauth implements Envoy's v3 external authorization protocol.
package extauth

import (
	"context"
	"database/sql"
	"errors"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/profile"
	core "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	auth "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	typ "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	status "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"log"
	"regexp"
	"strings"
	"time"
)

type Server struct {
	auth.UnimplementedAuthorizationServer
	DB *sql.DB
}

func deny(code codes.Code, httpCode typ.StatusCode) *auth.CheckResponse {
	return &auth.CheckResponse{Status: &status.Status{Code: int32(code)}, HttpResponse: &auth.CheckResponse_DeniedResponse{DeniedResponse: &auth.DeniedHttpResponse{Status: &typ.HttpStatus{Code: httpCode}}}}
}
func (s *Server) Check(ctx context.Context, req *auth.CheckRequest) (response *auth.CheckResponse, checkErr error) {
	h := req.GetAttributes().GetRequest().GetHttp()
	headers := h.GetHeaders()
	tenant, account := req.GetAttributes().GetContextExtensions()["tenant_id"], headers["x-account-id"]
	start := time.Now()
	path := strings.SplitN(h.GetPath(), "?", 2)[0]
	log.Printf("extauth check tenant=%q account=%q method=%q path=%q", tenant, account, h.GetMethod(), path)
	defer func() {
		log.Printf("extauth result tenant=%q account=%q code=%d duration=%s", tenant, account, response.GetStatus().GetCode(), time.Since(start))
	}()
	if tenant == "" || account == "" {
		log.Printf("extauth denied: missing identity tenant_present=%t account_present=%t", tenant != "", account != "")
		return deny(codes.Unauthenticated, typ.StatusCode_Unauthorized), nil
	}
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2)`, account, tenant).Scan(&exists); err != nil {
		log.Printf("extauth account lookup failed tenant=%q account=%q error=%v", tenant, account, err)
		return deny(codes.Unavailable, typ.StatusCode_ServiceUnavailable), nil
	}
	if !exists {
		log.Printf("extauth denied: account not found tenant=%q account=%q", tenant, account)
		return deny(codes.PermissionDenied, typ.StatusCode_Forbidden), nil
	}
	ok := &auth.OkHttpResponse{HeadersToRemove: []string{"x-holder-did", "x-holder-key", "x-holder-namespace", "x-holder-group", "x-holder-jwk-thumbprint", "x-sign-key", "x-sign-namespace", "x-sign-group"}}
	// Issuance uses the current binding key; approval uses the stable presentation key.
	log.Printf("extauth account found tenant=%q account=%q", tenant, account)
	approval := h.GetMethod() == "POST" && strings.HasPrefix(path, "/api/presentations/") && strings.HasSuffix(path, "/approve")
	if approval || (h.GetMethod() == "DELETE" && strings.HasPrefix(path, "/api/offers/accept/")) {
		var key, namespace string
		order := "DESC"
		purpose := "holder-signing"
		if approval {
			order = "ASC"
			purpose = "holder-presentation"
		}
		err := s.DB.QueryRowContext(ctx, `SELECT k.key_name,k.namespace FROM wallet_account.account_keys k JOIN wallet_account.accounts a ON a.id=k.account_id AND a.tenant_id=k.tenant_id WHERE a.id=$1 AND a.tenant_id=$2 AND k.purpose=$3 AND k.namespace=a.tenant_id ORDER BY k.generation `+order+` LIMIT 1`, account, tenant, purpose).Scan(&key, &namespace)
		if errors.Is(err, sql.ErrNoRows) || err != nil || key == "" {
			log.Printf("extauth denied: signing key unavailable tenant=%q account=%q error=%v", tenant, account, err)
			return deny(codes.Unavailable, typ.StatusCode_ServiceUnavailable), nil
		}
		log.Printf("extauth signing key resolved tenant=%q account=%q key=%q", tenant, account, key)
		group := account
		ok.HeadersToRemove = []string{"x-holder-did", "x-holder-jwk-thumbprint", "x-sign-key", "x-sign-namespace", "x-sign-group"}
		for _, v := range [][2]string{{"x-holder-key", key}, {"x-holder-namespace", namespace}, {"x-holder-group", group}} {
			ok.Headers = append(ok.Headers, &core.HeaderValueOption{Header: &core.HeaderValue{Key: v[0], Value: v[1]}, AppendAction: core.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD})
		}
		if approval {
			cfg, err := profile.Load()
			if err != nil {
				return deny(codes.Unavailable, typ.StatusCode_ServiceUnavailable), nil
			}
			resolved, err := cfg.Resolve(tenant, account, key)
			if err != nil || resolved.KeyNamespace != namespace || resolved.KeyGroup != group || resolved.KeyID != key {
				return deny(codes.Unavailable, typ.StatusCode_ServiceUnavailable), nil
			}
			did := resolved.DID
			if !regexp.MustCompile(`^did:[A-Za-z0-9:._%~-]+$`).MatchString(did) || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(key) {
				return deny(codes.Unavailable, typ.StatusCode_ServiceUnavailable), nil
			}
			ok.HeadersToRemove = []string{"x-holder-jwk-thumbprint", "x-sign-key", "x-sign-namespace", "x-sign-group"}
			ok.Headers = append(ok.Headers, &core.HeaderValueOption{Header: &core.HeaderValue{Key: "x-holder-did", Value: did}, AppendAction: core.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD})
		}
	}
	return &auth.CheckResponse{Status: &status.Status{Code: int32(codes.OK)}, HttpResponse: &auth.CheckResponse_OkResponse{OkResponse: ok}}, nil
}

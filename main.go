package main

import (
	"context"
	"database/sql"
	a "github.com/eclipse-xfsc/cloud-wallet-account-service/gen/accounts"
	transport "github.com/eclipse-xfsc/cloud-wallet-account-service/gen/http/accounts/server"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/events"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/extauth"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/keys"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
	pb "github.com/eclipse-xfsc/crypto-provider-core/v2/types/proto"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	_ "github.com/jackc/pgx/v5/stdlib"
	goahttp "goa.design/goa/v3/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func required(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("%s required", k)
	}
	return v
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, e := sql.Open("pgx", databaseURL())
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	s := store.Store{DB: db}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if e = s.Migrate(startup); e != nil {
		log.Fatal(e)
	}
	config, e := messagingConfig()
	if e != nil {
		log.Fatal(e)
	}
	closeEvents, e := events.Subscribe(ctx, config, s)
	if e != nil {
		log.Fatal(e)
	}
	defer closeEvents()
	if addr := os.Getenv("CRYPTO_GRPC_ADDR"); addr != "" {
		interval := 720 * time.Hour
		if raw := os.Getenv("KEY_ROTATION_INTERVAL"); raw != "" {
			interval, e = time.ParseDuration(raw)
			if e != nil || interval <= 0 {
				log.Fatal("invalid KEY_ROTATION_INTERVAL")
			}
		}
		conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		manager := keys.Manager{DB: db, Client: pb.NewCryptoProviderServiceClient(conn), Engine: required("CRYPTO_ENGINE"), Interval: interval}
		go manager.Run(ctx)
	}
	if addr := os.Getenv("EXT_AUTH_ADDR"); addr != "" {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			log.Fatal(err)
		}
		gs := grpc.NewServer()
		authv3.RegisterAuthorizationServer(gs, &extauth.Server{DB: db})
		go func() { <-ctx.Done(); gs.Stop() }()
		go func() {
			if err := gs.Serve(listener); err != nil && ctx.Err() == nil {
				log.Fatal(err)
			}
		}()
	}
	mux := goahttp.NewMuxer()
	srv := transport.New(a.NewEndpoints(service{s}), mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil)
	transport.Mount(mux, srv)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("X-Tenant-ID") == "" || r.Header.Get("X-Account-ID") == "" {
			http.Error(w, "unauthorized", 401)
			return
		}
		mux.ServeHTTP(w, r.WithContext(store.WithTenant(r.Context(), r.Header.Get("X-Tenant-ID"))))
	})
	h := &http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second}
	go func() {
		<-ctx.Done()
		c, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		h.Shutdown(c)
	}()
	if e = h.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}

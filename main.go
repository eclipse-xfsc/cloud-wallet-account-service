package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	a "github.com/eclipse-xfsc/cloud-wallet-account-service/gen/accounts"
	transport "github.com/eclipse-xfsc/cloud-wallet-account-service/gen/http/accounts/server"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/events"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
	_ "github.com/jackc/pgx/v5/stdlib"
	goahttp "goa.design/goa/v3/http"
	"log"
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
	s := store.Store{DB: db, Realm: required("KEYCLOAK_REALM_ID")}
	secret := required("GATEWAY_SHARED_SECRET")
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if e = s.Migrate(startup); e != nil {
		log.Fatal(e)
	}
	n, e := natsConnection()
	if e != nil {
		log.Fatal(e)
	}
	defer n.Close()
	if e = events.Subscribe(n, s); e != nil {
		log.Fatal(e)
	}
	mux := goahttp.NewMuxer()
	srv := transport.New(a.NewEndpoints(service{s}), mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil)
	transport.Mount(mux, srv)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gateway-Secret")), []byte(secret)) != 1 || r.Header.Get("X-Account-ID") == "" {
			http.Error(w, "unauthorized", 401)
			return
		}
		mux.ServeHTTP(w, r)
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
	n.Drain()
}

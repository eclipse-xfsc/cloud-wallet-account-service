package main

import (
	"github.com/nats-io/nats.go"
	"net"
	"net/url"
	"os"
)

func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func databaseURL() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(required("POSTGRES_HOST"), envDefault("POSTGRES_PORT", "5432")), Path: "/" + required("POSTGRES_DATABASE"), User: url.UserPassword(required("POSTGRES_USERNAME"), required("POSTGRES_PASSWORD"))}
	q := u.Query()
	q.Set("sslmode", envDefault("POSTGRES_SSLMODE", "require"))
	u.RawQuery = q.Encode()
	return u.String()
}
func natsConnection() (*nats.Conn, error) {
	endpoint := required("NATS_URL")
	if os.Getenv("NATS_USERNAME") != "" || os.Getenv("NATS_PASSWORD") != "" {
		return nats.Connect(endpoint, nats.UserInfo(required("NATS_USERNAME"), required("NATS_PASSWORD")))
	}
	return nats.Connect(endpoint)
}

package main

import (
	"fmt"
	provider "github.com/eclipse-xfsc/cloud-event-provider"
	"net"
	"net/url"
	"os"
	"time"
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
	u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(required("POSTGRES_HOST"), envDefault("POSTGRES_PORT", "5432")), Path: "/" + required("POSTGRES_DATABASE"), User: url.UserPassword(required("POSTGRES_USER"), required("POSTGRES_PASSWORD"))}
	q := u.Query()
	q.Set("sslmode", envDefault("POSTGRES_SSLMODE", "require"))
	u.RawQuery = q.Encode()
	return u.String()
}
func messagingConfig() (provider.Config, error) {
	endpoint := required("NATS_URL")
	if os.Getenv("NATS_USERNAME") != "" || os.Getenv("NATS_PASSWORD") != "" {
		u, err := url.Parse(endpoint)
		if err != nil {
			return provider.Config{}, err
		}
		if u.Host == "" {
			return provider.Config{}, fmt.Errorf("authenticated NATS_URL must be a URL")
		}
		u.User = url.UserPassword(required("NATS_USERNAME"), required("NATS_PASSWORD"))
		endpoint = u.String()
	}
	timeout, err := time.ParseDuration(envDefault("NATS_REQUEST_TIMEOUT", "10s"))
	if err != nil || timeout <= 0 {
		return provider.Config{}, fmt.Errorf("invalid NATS_REQUEST_TIMEOUT")
	}
	return provider.Config{Protocol: provider.ProtocolTypeNats, Settings: provider.NatsConfig{Url: endpoint, QueueGroup: envDefault("NATS_QUEUEGROUP", "wallet-account"), TimeoutInSec: timeout}}, nil
}

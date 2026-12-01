package events

import (
	"context"
	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
	messaging "github.com/eclipse-xfsc/nats-message-library"
	"testing"
)

func TestInvalidEnvelope(t *testing.T) {
	e := cloudevents.NewEvent()
	if Handle(context.Background(), store.Store{}, messaging.TenantIdentityUserCreated, e) == nil {
		t.Fatal("invalid event accepted")
	}
}
func TestMissingRealm(t *testing.T) {
	e := cloudevents.NewEvent()
	e.SetID("e1")
	e.SetSource("urn:xfsc:keycloak")
	e.SetType(messaging.TenantIdentityUserCreatedEventType)
	if err := e.SetData(cloudevents.ApplicationJSON, messaging.TenantIdentityUserEvent{UserID: "u"}); err != nil {
		t.Fatal(err)
	}
	if Handle(context.Background(), store.Store{}, messaging.TenantIdentityUserCreated, e) == nil {
		t.Fatal("missing realm accepted")
	}
}

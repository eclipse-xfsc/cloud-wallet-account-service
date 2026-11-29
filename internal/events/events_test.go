package events

import (
	"context"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
	"testing"
)

func TestInvalidEnvelope(t *testing.T) {
	if Handle(context.Background(), store.Store{}, Created, []byte(`{"specversion":"1.0"}`)) == nil {
		t.Fatal("missing event id accepted")
	}
}
func TestOtherRealm(t *testing.T) {
	raw := []byte(`{"specversion":"1.0","id":"e1","source":"urn:xfsc:keycloak","type":"org.eclipse.xfsc.identity.user.created","data":{"realmId":"other","userId":"u"}}`)
	if err := Handle(context.Background(), store.Store{Realm: "local"}, Created, raw); err != nil {
		t.Fatal(err)
	}
}

package events

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
	messaging "github.com/eclipse-xfsc/nats-message-library"
	"github.com/nats-io/nats.go"
	"log"
	"time"
)

const Created = "tenant.management.identity.user.created"
const Deleted = "tenant.management.identity.user.deleted"

type Envelope struct {
	ID          string          `json:"id"`
	Source      string          `json:"source"`
	Type        string          `json:"type"`
	SpecVersion string          `json:"specversion"`
	Data        json.RawMessage `json:"data"`
}
type Identity struct {
	TenantID string  `json:"tenantId"`
	Realm    string  `json:"realmId"`
	ID       string  `json:"userId"`
	First    *string `json:"firstName"`
	Last     *string `json:"lastName"`
	Email    *string `json:"email"`
}

func Handle(ctx context.Context, s store.Store, subject string, raw []byte) error {
	var e Envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		return err
	}
	if e.SpecVersion != "1.0" || e.ID == "" {
		return fmt.Errorf("invalid CloudEvent")
	}
	switch subject {
	case Created, Deleted:
		var d Identity
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return err
		}
		expected := "org.eclipse.xfsc.identity.user.created"
		if subject == Deleted {
			expected = "org.eclipse.xfsc.identity.user.deleted"
		}
		if e.Source != "urn:xfsc:keycloak" || e.Type != expected {
			return fmt.Errorf("unexpected identity event")
		}
		return s.Identity(ctx, e.ID, d.ID, d.Realm, d.TenantID, d.First, d.Last, d.Email, subject == Deleted)
	case "accounts.record":
		var d struct {
			messaging.HistoryRecord
			TenantID string `json:"tenantId"`
		}
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return err
		}
		if d.TenantID == "" || d.UserId == "" || e.Type == "" {
			return fmt.Errorf("invalid history event")
		}
		_, err := s.DB.ExecContext(ctx, "INSERT INTO wallet_account.history(id,account_id,event_type,message,tenant_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", e.ID, d.UserId, e.Type, d.Message, d.TenantID)
		return err
	}
	return fmt.Errorf("unknown subject")
}
func Subscribe(n *nats.Conn, s store.Store) error {
	for _, subject := range []string{Created, Deleted, "accounts.record"} {
		_, err := n.QueueSubscribe(subject, "wallet-account", func(m *nats.Msg) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := Handle(ctx, s, m.Subject, m.Data); err != nil {
				log.Printf("event handling failed: %v", err)
			}
		})
		if err != nil {
			return err
		}
	}
	return n.FlushTimeout(5 * time.Second)
}

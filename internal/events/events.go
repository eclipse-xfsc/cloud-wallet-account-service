package events

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/cloudevents/sdk-go/v2/event"
	provider "github.com/eclipse-xfsc/cloud-event-provider"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
	messaging "github.com/eclipse-xfsc/nats-message-library"
)

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func Handle(ctx context.Context, s store.Store, subject string, e event.Event) error {
	if err := e.Validate(); err != nil {
		return err
	}
	if e.SpecVersion() != "1.0" {
		return fmt.Errorf("unsupported CloudEvent version")
	}
	switch subject {
	case messaging.TenantIdentityUserCreated, messaging.TenantIdentityUserDeleted:
		deleted := subject == messaging.TenantIdentityUserDeleted
		expected := messaging.TenantIdentityUserCreatedEventType
		if deleted {
			expected = messaging.TenantIdentityUserDeletedEventType
		}
		if e.Source() != "urn:xfsc:keycloak" || e.Type() != expected {
			return fmt.Errorf("unexpected identity event")
		}
		var d messaging.TenantIdentityUserEvent
		if err := e.DataAs(&d); err != nil {
			return err
		}
		if err := d.Validate(); err != nil {
			return err
		}
		if e.Subject() != "" && e.Subject() != d.UserID {
			return fmt.Errorf("subject does not match userId")
		}
		return s.Identity(ctx, e.ID(), d.UserID, d.RealmID, optional(d.FirstName), optional(d.LastName), optional(d.Email), deleted)
	case messaging.TopicRetrevialPublication:
		if e.Type() != messaging.EventTypeRetrievalReceivedNotification {
			return nil
		}
		var d messaging.RetrievalNotification
		if err := e.DataAs(&d); err != nil {
			return err
		}
		if d.TenantId == "" || d.GroupId == "" || d.RequestId == "" {
			return fmt.Errorf("invalid retrieval notification")
		}
		return s.RecordHistory(ctx, e.Source(), e.ID(), d.TenantId, d.GroupId, e.Type(), "Credential offer received")

	}
	return fmt.Errorf("unknown subject %q", subject)
}

func Subscribe(ctx context.Context, config provider.Config, s store.Store) (func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	var clients []*provider.CloudEventProviderClient
	var wg sync.WaitGroup
	closeAll := func() {
		cancel()
		wg.Wait()
		for _, client := range clients {
			if err := client.Close(); err != nil {
				log.Printf("event provider close: %v", err)
			}
		}
	}
	for _, subject := range []string{messaging.TenantIdentityUserCreated, messaging.TenantIdentityUserDeleted, messaging.TopicRetrevialPublication} {
		client, err := provider.New(config, provider.ConnectionTypeSub, subject)
		if err != nil {
			closeAll()
			return nil, fmt.Errorf("subscribe %s: %w", subject, err)
		}
		clients = append(clients, client)
	}
	for i, subject := range []string{messaging.TenantIdentityUserCreated, messaging.TenantIdentityUserDeleted, messaging.TopicRetrevialPublication} {
		client := clients[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := client.SubCtx(ctx, func(e event.Event) {
				callCtx, done := context.WithTimeout(ctx, 10*time.Second)
				defer done()
				if err := Handle(callCtx, s, subject, e); err != nil {
					log.Printf("event handling failed (%s): %v", subject, err)
				}
			})
			if ctx.Err() == nil {
				log.Fatalf("event receiver stopped (%s): %v", subject, err)
			}
		}()
	}
	return closeAll, nil
}

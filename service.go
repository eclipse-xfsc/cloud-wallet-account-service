package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	a "github.com/eclipse-xfsc/cloud-wallet-account-service/gen/accounts"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/store"
)

type service struct{ store.Store }

var _ a.Service = service{}

func failure(e error) error {
	log.Printf("account API database operation failed: %v", e)
	if errors.Is(e, sql.ErrNoRows) {
		return a.MakeNotFound(errors.New("account not found"))
	}
	return a.MakeInternal(errors.New("database operation failed"))
}
func (s service) Profile(ctx context.Context, p *a.ProfilePayload) (*a.Account, error) {
	r := &a.Account{}
	e := s.DB.QueryRowContext(ctx, "SELECT id,first_name,last_name,email FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2", p.AccountID, store.Tenant(ctx)).Scan(&r.ID, &r.FirstName, &r.LastName, &r.Email)
	if e != nil {
		return nil, failure(e)
	}
	return r, nil
}
func (s service) readSettings(ctx context.Context, id string) (*a.Settings, error) {
	r := &a.Settings{}
	e := s.DB.QueryRowContext(ctx, "SELECT language,history_limit FROM wallet_account.settings WHERE account_id=$1 AND tenant_id=$2", id, store.Tenant(ctx)).Scan(&r.Language, &r.HistoryLimit)
	if e != nil {
		return nil, failure(e)
	}
	return r, nil
}
func (s service) GetSettings(ctx context.Context, p *a.GetSettingsPayload) (*a.Settings, error) {
	return s.readSettings(ctx, p.AccountID)
}
func (s service) Language(ctx context.Context, p *a.LanguagePayload) (*a.Settings, error) {
	r := &a.Settings{}
	e := s.DB.QueryRowContext(ctx, "UPDATE wallet_account.settings SET language=$2 WHERE account_id=$1 AND tenant_id=$3 RETURNING language,history_limit", p.AccountID, p.Language, store.Tenant(ctx)).Scan(&r.Language, &r.HistoryLimit)
	if e != nil {
		return nil, failure(e)
	}
	return r, nil
}
func (s service) UpdateSettings(ctx context.Context, p *a.UpdateSettingsPayload) (*a.Settings, error) {
	r := &a.Settings{}
	e := s.DB.QueryRowContext(ctx, "UPDATE wallet_account.settings SET language=$2,history_limit=$3 WHERE account_id=$1 AND tenant_id=$4 RETURNING language,history_limit", p.AccountID, p.Language, p.HistoryLimit, store.Tenant(ctx)).Scan(&r.Language, &r.HistoryLimit)
	if e != nil {
		return nil, failure(e)
	}
	return r, nil
}
func (s service) HistoryEndpoint(ctx context.Context, p *a.HistoryEndpointPayload) ([]*a.HistoryEntry, error) {
	if _, e := s.readSettings(ctx, p.AccountID); e != nil {
		return nil, e
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT id,event_type,message,created_at FROM wallet_account.history WHERE account_id=$1 AND tenant_id=$2 ORDER BY created_at DESC,id LIMIT (SELECT history_limit FROM wallet_account.settings WHERE account_id=$1 AND tenant_id=$2)", p.AccountID, store.Tenant(ctx))
	if e != nil {
		return nil, failure(e)
	}
	defer rows.Close()
	out := make([]*a.HistoryEntry, 0)
	for rows.Next() {
		r := &a.HistoryEntry{}
		var t time.Time
		if e = rows.Scan(&r.ID, &r.Type, &r.Event, &t); e != nil {
			return nil, failure(e)
		}
		r.Timestamp = t.UTC().Format(time.RFC3339Nano)
		out = append(out, r)
	}
	if e = rows.Err(); e != nil {
		return nil, failure(e)
	}
	log.Printf("history read tenant=%q account=%q entries=%d", store.Tenant(ctx), p.AccountID, len(out))
	return out, nil
}

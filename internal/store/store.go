package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"log"
)

//go:embed migrations/001.up.sql
var migration string

type tenantKey struct{}

func WithTenant(ctx context.Context, tenant string) context.Context {
	return context.WithValue(ctx, tenantKey{}, tenant)
}
func Tenant(ctx context.Context) string { v, _ := ctx.Value(tenantKey{}).(string); return v }

type Store struct {
	DB *sql.DB
}

func (s Store) Migrate(ctx context.Context) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(48193021)"); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS public.xfsc_account_migrations(version integer PRIMARY KEY)"); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM public.xfsc_account_migrations WHERE version > 1)").Scan(&exists); e != nil {
		return e
	}
	if exists {
		return errors.New("legacy schema: fresh database required for consolidated migration")
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM public.xfsc_account_migrations WHERE version=1)").Scan(&exists); e != nil {
		return e
	}
	log.Printf("migration version=1 already_applied=%t", exists)
	if !exists {
		if _, e = tx.ExecContext(ctx, migration); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO public.xfsc_account_migrations VALUES(1)"); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s Store) Identity(ctx context.Context, eventID, id, tenantID string, first, last, email *string, deleted bool) error {
	if id == "" || eventID == "" || tenantID == "" {
		return errors.New("invalid identity event")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1)::bigint)", id); e != nil {
		return e
	}

	r, e := tx.ExecContext(ctx, "INSERT INTO wallet_account.identity_events VALUES($1,$2) ON CONFLICT DO NOTHING", tenantID, eventID)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		log.Printf("identity duplicate tenant=%q account=%q event=%q", tenantID, id, eventID)
		return tx.Commit()
	}
	log.Printf("identity transaction tenant=%q account=%q deleted=%t", tenantID, id, deleted)
	if deleted {
		_, e = tx.ExecContext(ctx, "INSERT INTO wallet_account.deleted_accounts VALUES($1,$2) ON CONFLICT DO NOTHING", tenantID, id)
		if e == nil {
			_, e = tx.ExecContext(ctx, "DELETE FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2", id, tenantID)
		}
	} else {
		_, e = tx.ExecContext(ctx, `INSERT INTO wallet_account.accounts(id,tenant_id,first_name,last_name,email) SELECT $1,$2,COALESCE($3,''),COALESCE($4,''),COALESCE($5,'') WHERE NOT EXISTS(SELECT 1 FROM wallet_account.deleted_accounts WHERE id=$1 AND tenant_id=$2) ON CONFLICT(id) DO UPDATE SET first_name=COALESCE($3,accounts.first_name),last_name=COALESCE($4,accounts.last_name),email=COALESCE($5,accounts.email) WHERE accounts.tenant_id=EXCLUDED.tenant_id`, id, tenantID, first, last, email)
		if e == nil {
			_, e = tx.ExecContext(ctx, "INSERT INTO wallet_account.settings(account_id,tenant_id) SELECT id,tenant_id FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2 ON CONFLICT DO NOTHING", id, tenantID)
		}
	}
	if e != nil {
		return fmt.Errorf("identity: %w", e)
	}
	var present bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2)", id, tenantID).Scan(&present); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("identity committed tenant=%q account=%q present=%t", tenantID, id, present)
	return nil
}

// RecordHistory projects a domain event only for an existing account in the same tenant.
func (s Store) RecordHistory(ctx context.Context, source, eventID, tenantID, accountID, eventType, message string) error {
	result, err := s.DB.ExecContext(ctx, `INSERT INTO wallet_account.history(id,account_id,event_type,message,tenant_id) SELECT $1,$2,$3,$4,$5 FROM wallet_account.accounts WHERE id=$2 AND tenant_id=$5 ON CONFLICT DO NOTHING`, fmt.Sprintf("%d:%s%s", len(source), source, eventID), accountID, eventType, message, tenantID)
	if err == nil {
		n, e := result.RowsAffected()
		log.Printf("history projection tenant=%q account=%q rows=%d rows_error=%v", tenantID, accountID, n, e)
	}
	return err
}

package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

//go:embed migrations/001.up.sql
var migration string

//go:embed migrations/002.up.sql
var keyMigration string

//go:embed migrations/003.up.sql
var tenantMigration string

//go:embed migrations/004.up.sql
var multiMigration string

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
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM public.xfsc_account_migrations WHERE version=1)").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		if _, e = tx.ExecContext(ctx, migration); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO public.xfsc_account_migrations VALUES(1)"); e != nil {
			return e
		}
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM public.xfsc_account_migrations WHERE version=2)").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		if _, e = tx.ExecContext(ctx, keyMigration); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO public.xfsc_account_migrations VALUES(2)"); e != nil {
			return e
		}
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM public.xfsc_account_migrations WHERE version=3)").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		if _, e = tx.ExecContext(ctx, tenantMigration); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO public.xfsc_account_migrations VALUES(3)"); e != nil {
			return e
		}
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM public.xfsc_account_migrations WHERE version=4)").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		if _, e = tx.ExecContext(ctx, multiMigration); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO public.xfsc_account_migrations VALUES(4)"); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s Store) Identity(ctx context.Context, eventID, id, realm, tenantID string, first, last, email *string, deleted bool) error {
	if realm == "" || id == "" || eventID == "" || tenantID == "" {
		return errors.New("invalid identity event")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1)::bigint)", tenantID+"/"+id); e != nil {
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
		return tx.Commit()
	}
	if deleted {
		_, e = tx.ExecContext(ctx, "INSERT INTO wallet_account.deleted_accounts VALUES($1,$2) ON CONFLICT DO NOTHING", tenantID, id)
		if e == nil {
			_, e = tx.ExecContext(ctx, "DELETE FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2", id, tenantID)
		}
	} else {
		_, e = tx.ExecContext(ctx, `INSERT INTO wallet_account.accounts(id,realm_id,tenant_id,first_name,last_name,email) SELECT $1,$2,$6,COALESCE($3,''),COALESCE($4,''),COALESCE($5,'') WHERE NOT EXISTS(SELECT 1 FROM wallet_account.deleted_accounts WHERE id=$1 AND tenant_id=$6) AND NOT EXISTS(SELECT 1 FROM wallet_account.legacy_deleted_accounts WHERE id=$1) ON CONFLICT(tenant_id,id) DO UPDATE SET tenant_id=EXCLUDED.tenant_id,first_name=COALESCE($3,accounts.first_name),last_name=COALESCE($4,accounts.last_name),email=COALESCE($5,accounts.email)`, id, realm, first, last, email, tenantID)
		if e == nil {
			_, e = tx.ExecContext(ctx, "INSERT INTO wallet_account.settings(account_id,tenant_id) SELECT id,tenant_id FROM wallet_account.accounts WHERE id=$1 AND tenant_id=$2 ON CONFLICT DO NOTHING", id, tenantID)
		}
	}
	if e != nil {
		return fmt.Errorf("identity: %w", e)
	}
	return tx.Commit()
}

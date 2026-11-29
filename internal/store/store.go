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

type Store struct {
	DB    *sql.DB
	Realm string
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
	return tx.Commit()
}
func (s Store) Identity(ctx context.Context, eventID, id, realm string, first, last, email *string, deleted bool) error {
	if realm != s.Realm || id == "" || eventID == "" {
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
	r, e := tx.ExecContext(ctx, "INSERT INTO wallet_account.identity_events VALUES($1) ON CONFLICT DO NOTHING", eventID)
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
		_, e = tx.ExecContext(ctx, "INSERT INTO wallet_account.deleted_accounts VALUES($1) ON CONFLICT DO NOTHING", id)
		if e == nil {
			_, e = tx.ExecContext(ctx, "DELETE FROM wallet_account.accounts WHERE id=$1", id)
		}
	} else {
		_, e = tx.ExecContext(ctx, `INSERT INTO wallet_account.accounts(id,realm_id,first_name,last_name,email) SELECT $1,$2,COALESCE($3,''),COALESCE($4,''),COALESCE($5,'') WHERE NOT EXISTS(SELECT 1 FROM wallet_account.deleted_accounts WHERE id=$1) ON CONFLICT(id) DO UPDATE SET first_name=COALESCE($3,accounts.first_name),last_name=COALESCE($4,accounts.last_name),email=COALESCE($5,accounts.email)`, id, realm, first, last, email)
		if e == nil {
			_, e = tx.ExecContext(ctx, "INSERT INTO wallet_account.settings(account_id) SELECT id FROM wallet_account.accounts WHERE id=$1 ON CONFLICT DO NOTHING", id)
		}
	}
	if e != nil {
		return fmt.Errorf("identity: %w", e)
	}
	return tx.Commit()
}

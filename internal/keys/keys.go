// Package keys provisions immutable key generations. Existing generations are retained.
package keys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/eclipse-xfsc/crypto-provider-core/v2/types"
	pb "github.com/eclipse-xfsc/crypto-provider-core/v2/types/proto"
)

type Manager struct {
	DB       *sql.DB
	Client   pb.CryptoProviderServiceClient
	Engine   string
	Interval time.Duration
}

func (m Manager) Ensure(ctx context.Context, account, purpose string, kind types.KeyType) error {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1)::bigint)", account); err != nil {
		return err
	}
	var tenantID sql.NullString
	if err = tx.QueryRowContext(ctx, "SELECT tenant_id FROM wallet_account.accounts WHERE id=$1", account).Scan(&tenantID); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if !tenantID.Valid || tenantID.String == "" {
		return errors.New("account has no trusted tenant ID")
	}
	var generation int
	var created time.Time
	err = tx.QueryRowContext(ctx, "SELECT generation,created_at FROM wallet_account.account_keys WHERE account_id=$1 AND purpose=$2 ORDER BY generation DESC LIMIT 1", account, purpose).Scan(&generation, &created)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && time.Since(created) < m.Interval {
		return tx.Commit()
	}
	generation++
	name := fmt.Sprintf("%s-%d", purpose, generation)
	c := types.CryptoContext{Namespace: tenantID.String, Group: account, Engine: m.Engine, Context: ctx}
	r, err := m.Client.IsCryptoContextExisting(ctx, &pb.IsContextExistingRequest{Ctx: types.ToProtoContext(c)})
	if err != nil {
		return err
	}
	if !r.Value {
		if _, err = m.Client.CreateCryptoContext(ctx, &pb.CreateContextRequest{Ctx: types.ToProtoContext(c)}); err != nil {
			return err
		}
	}
	id := types.CryptoIdentifier{KeyId: name, CryptoContext: c}
	k, err := m.Client.IsKeyExisting(ctx, &pb.IsKeyExistingRequest{Identifier: types.ToProtoIdentifier(id)})
	if err != nil {
		return err
	}
	if !k.Value {
		if _, err = m.Client.GenerateKey(ctx, &pb.GenerateKeyRequest{Parameter: types.ToProtoKeyParam(types.CryptoKeyParameter{Identifier: id, KeyType: kind})}); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO wallet_account.account_keys(account_id,purpose,generation,namespace,key_name) VALUES($1,$2,$3,$4,$5)", account, purpose, generation, tenantID.String, name); err != nil {
		return err
	}
	return tx.Commit()
}

func (m Manager) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := m.scan(ctx); err != nil && ctx.Err() == nil {
			log.Printf("key provisioning: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (m Manager) scan(ctx context.Context) error {
	rows, err := m.DB.QueryContext(ctx, "SELECT id FROM wallet_account.accounts ORDER BY id")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		for _, p := range []struct {
			name string
			kind types.KeyType
		}{{"holder-signing", types.Ecdsap256}, {"holder-encryption", types.Rsa2048}} {
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			err = m.Ensure(c, id, p.name, p.kind)
			cancel()
			if err != nil {
				log.Printf("key provisioning %s: %v", p.name, err)
			}
		}
	}
	return nil
}

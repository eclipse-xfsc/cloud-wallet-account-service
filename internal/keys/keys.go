// Package keys provisions immutable key generations.
// Existing generations are retained.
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
	DB        *sql.DB
	Client    pb.CryptoProviderServiceClient
	Engine    string
	Namespace string
	Interval  time.Duration
}

func (m Manager) Ensure(
	ctx context.Context,
	tenant, account, purpose string,
	kind types.KeyType,
) error {
	log.Printf(
		"key ensure tenant=%q account=%q purpose=%q",
		tenant, account, purpose,
	)

	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err = tx.ExecContext(
		ctx,
		"SELECT pg_advisory_xact_lock(hashtext($1)::bigint)",
		tenant+"/"+account,
	); err != nil {
		return err
	}

	var tenantID sql.NullString

	err = tx.QueryRowContext(
		ctx,
		`SELECT tenant_id
		 FROM wallet_account.accounts
		 WHERE id=$1 AND tenant_id=$2`,
		account, tenant,
	).Scan(&tenantID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}

	if !tenantID.Valid || tenantID.String == "" {
		return errors.New("account has no trusted tenant ID")
	}

	namespace := m.Namespace
	if namespace == "" {
		namespace = "pcm-cloud"
	}

	// One Transit engine per tenant.
	group := tenantID.String

	interval := m.Interval
	if interval <= 0 {
		interval = 720 * time.Hour
	}

	var generation int
	var created time.Time
	var previousNamespace string
	var previousKeyName string

	err = tx.QueryRowContext(
		ctx,
		`SELECT generation, created_at, namespace, key_name
		 FROM wallet_account.account_keys
		 WHERE account_id=$1
		   AND purpose=$2
		   AND tenant_id=$3
		 ORDER BY generation DESC
		 LIMIT 1`,
		account, purpose, tenant,
	).Scan(
		&generation,
		&created,
		&previousNamespace,
		&previousKeyName,
	)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	expectedKeyName := fmt.Sprintf(
		"%s-%s-%d",
		account, purpose, generation,
	)

	// Only reuse generations belonging to the current
	// namespace and key naming scheme.
	if err == nil &&
		previousNamespace == namespace &&
		previousKeyName == expectedKeyName &&
		time.Since(created) < interval {

		log.Printf(
			"key current tenant=%q account=%q purpose=%q generation=%d",
			tenant, account, purpose, generation,
		)

		return tx.Commit()
	}

	generation++

	// Account-specific key inside the shared tenant engine.
	name := fmt.Sprintf(
		"%s-%s-%d",
		account, purpose, generation,
	)

	c := types.CryptoContext{
		Namespace: namespace,
		Group:     group,
		Engine:    m.Engine,
		Context:   ctx,
	}

	log.Printf(
		"crypto context namespace=%q group=%q engine=%q key=%q",
		namespace, group, m.Engine, name,
	)

	r, err := m.Client.IsCryptoContextExisting(
		ctx,
		&pb.IsContextExistingRequest{
			Ctx: types.ToProtoContext(c),
		},
	)
	if err != nil {
		return fmt.Errorf(
			"check crypto context %s/%s: %w",
			namespace, group, err,
		)
	}

	log.Printf(
		"crypto context namespace=%q group=%q exists=%t",
		namespace, group, r.Value,
	)

	if !r.Value {
		_, err = m.Client.CreateCryptoContext(
			ctx,
			&pb.CreateContextRequest{
				Ctx: types.ToProtoContext(c),
			},
		)
		if err != nil {
			return fmt.Errorf(
				"create crypto context %s/%s: %w",
				namespace, group, err,
			)
		}

		log.Printf(
			"crypto context created namespace=%q group=%q",
			namespace, group,
		)
	}

	id := types.CryptoIdentifier{
		KeyId:         name,
		CryptoContext: c,
	}

	k, err := m.Client.IsKeyExisting(
		ctx,
		&pb.IsKeyExistingRequest{
			Identifier: types.ToProtoIdentifier(id),
		},
	)
	if err != nil {
		return fmt.Errorf(
			"check crypto key %s/%s/%s: %w",
			namespace, group, name, err,
		)
	}

	log.Printf(
		"crypto key namespace=%q group=%q key=%q exists=%t",
		namespace, group, name, k.Value,
	)

	if !k.Value {
		_, err = m.Client.GenerateKey(
			ctx,
			&pb.GenerateKeyRequest{
				Parameter: types.ToProtoKeyParam(
					types.CryptoKeyParameter{
						Identifier: id,
						KeyType:    kind,
					},
				),
			},
		)
		if err != nil {
			return fmt.Errorf(
				"generate crypto key %s/%s/%s: %w",
				namespace, group, name, err,
			)
		}

		log.Printf(
			"crypto key created namespace=%q group=%q key=%q",
			namespace, group, name,
		)
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO wallet_account.account_keys(
			account_id,
			purpose,
			generation,
			namespace,
			key_name,
			tenant_id
		) VALUES($1,$2,$3,$4,$5,$6)`,
		account,
		purpose,
		generation,
		namespace,
		name,
		tenantID.String,
	)
	if err != nil {
		return fmt.Errorf("store key generation: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	log.Printf(
		"key committed tenant=%q account=%q namespace=%q group=%q key=%q",
		tenant, account, namespace, group, name,
	)

	return nil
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
	rows, err := m.DB.QueryContext(
		ctx,
		`SELECT id, tenant_id
		 FROM wallet_account.accounts
		 ORDER BY id`,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids [][2]string

	for rows.Next() {
		var id, tenant string

		if err = rows.Scan(&id, &tenant); err != nil {
			return err
		}

		ids = append(ids, [2]string{tenant, id})
	}

	if err = rows.Err(); err != nil {
		return err
	}

	rows.Close()

	log.Printf("key scan accounts=%d", len(ids))

	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		for _, p := range []struct {
			name string
			kind types.KeyType
		}{
			{"holder-signing", types.Ecdsap256},
			{"holder-encryption", types.Rsa2048},
		} {
			c, cancel := context.WithTimeout(
				ctx,
				30*time.Second,
			)

			err = m.Ensure(c, id[0], id[1], p.name, p.kind)
			cancel()

			if err != nil {
				log.Printf(
					"key provisioning tenant=%q account=%q purpose=%q error=%v",
					id[0], id[1], p.name, err,
				)
			}
		}
	}

	return nil
}

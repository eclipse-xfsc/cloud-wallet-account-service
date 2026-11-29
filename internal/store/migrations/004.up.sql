-- Legacy accounts must be backfilled with verified tenant IDs before migration.
ALTER TABLE wallet_account.accounts ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE wallet_account.settings ADD COLUMN tenant_id text;
ALTER TABLE wallet_account.history ADD COLUMN tenant_id text;
ALTER TABLE wallet_account.account_keys ADD COLUMN tenant_id text;
UPDATE wallet_account.settings s SET tenant_id=a.tenant_id FROM wallet_account.accounts a WHERE a.id=s.account_id;
UPDATE wallet_account.history s SET tenant_id=a.tenant_id FROM wallet_account.accounts a WHERE a.id=s.account_id;
UPDATE wallet_account.account_keys s SET tenant_id=a.tenant_id FROM wallet_account.accounts a WHERE a.id=s.account_id;
ALTER TABLE wallet_account.settings DROP CONSTRAINT settings_account_id_fkey;
ALTER TABLE wallet_account.history DROP CONSTRAINT history_account_id_fkey;
ALTER TABLE wallet_account.account_keys DROP CONSTRAINT account_keys_account_id_fkey;
ALTER TABLE wallet_account.accounts DROP CONSTRAINT accounts_pkey, ADD PRIMARY KEY(tenant_id,id);
ALTER TABLE wallet_account.settings DROP CONSTRAINT settings_pkey, ADD PRIMARY KEY(tenant_id,account_id), ADD FOREIGN KEY(tenant_id,account_id) REFERENCES wallet_account.accounts(tenant_id,id) ON DELETE CASCADE;
ALTER TABLE wallet_account.history ALTER COLUMN tenant_id SET NOT NULL, DROP CONSTRAINT history_pkey, ADD PRIMARY KEY(tenant_id,id), ADD FOREIGN KEY(tenant_id,account_id) REFERENCES wallet_account.accounts(tenant_id,id) ON DELETE CASCADE;
ALTER TABLE wallet_account.account_keys DROP CONSTRAINT account_keys_pkey, ADD PRIMARY KEY(tenant_id,account_id,purpose,generation), ADD FOREIGN KEY(tenant_id,account_id) REFERENCES wallet_account.accounts(tenant_id,id) ON DELETE CASCADE;
-- Old tombstones lack tenant provenance; preserve them separately for operator review.
ALTER TABLE wallet_account.deleted_accounts RENAME TO legacy_deleted_accounts;
CREATE TABLE wallet_account.deleted_accounts(tenant_id text NOT NULL,id text NOT NULL,PRIMARY KEY(tenant_id,id));
ALTER TABLE wallet_account.identity_events RENAME TO legacy_identity_events;
CREATE TABLE wallet_account.identity_events(tenant_id text NOT NULL,id text NOT NULL,PRIMARY KEY(tenant_id,id));

CREATE SCHEMA IF NOT EXISTS wallet_account;
CREATE TABLE wallet_account.accounts (id text PRIMARY KEY, tenant_id text NOT NULL, first_name text NOT NULL DEFAULT '', last_name text NOT NULL DEFAULT '', email text NOT NULL DEFAULT '');
ALTER TABLE wallet_account.accounts ADD UNIQUE (tenant_id,id);
CREATE TABLE wallet_account.settings (tenant_id text NOT NULL, account_id text NOT NULL, language text NOT NULL DEFAULT 'de' CHECK(language IN ('de','en')), history_limit integer NOT NULL DEFAULT 50 CHECK(history_limit BETWEEN 1 AND 1000), PRIMARY KEY(tenant_id,account_id), FOREIGN KEY(tenant_id,account_id) REFERENCES wallet_account.accounts(tenant_id,id) ON DELETE CASCADE);
CREATE TABLE wallet_account.history (tenant_id text NOT NULL, id text NOT NULL, account_id text NOT NULL, event_type text NOT NULL, message text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(tenant_id,id), FOREIGN KEY(tenant_id,account_id) REFERENCES wallet_account.accounts(tenant_id,id) ON DELETE CASCADE);
CREATE INDEX history_account_time ON wallet_account.history(tenant_id,account_id,created_at DESC,id);
CREATE TABLE wallet_account.identity_events (tenant_id text NOT NULL,id text NOT NULL,PRIMARY KEY(tenant_id,id));
CREATE TABLE wallet_account.deleted_accounts (tenant_id text NOT NULL,id text NOT NULL,PRIMARY KEY(tenant_id,id));
CREATE TABLE wallet_account.account_keys (tenant_id text NOT NULL,account_id text NOT NULL,purpose text NOT NULL,generation integer NOT NULL CHECK(generation > 0),namespace text NOT NULL,key_name text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(tenant_id,account_id,purpose,generation),FOREIGN KEY(tenant_id,account_id) REFERENCES wallet_account.accounts(tenant_id,id) ON DELETE CASCADE);

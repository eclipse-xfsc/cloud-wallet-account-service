CREATE SCHEMA IF NOT EXISTS wallet_account;
CREATE TABLE wallet_account.accounts (id text PRIMARY KEY, realm_id text NOT NULL, first_name text NOT NULL DEFAULT '', last_name text NOT NULL DEFAULT '', email text NOT NULL DEFAULT '');
CREATE TABLE wallet_account.settings (account_id text PRIMARY KEY REFERENCES wallet_account.accounts(id) ON DELETE CASCADE, language text NOT NULL DEFAULT 'de' CHECK(language IN ('de','en')), history_limit integer NOT NULL DEFAULT 50 CHECK(history_limit BETWEEN 1 AND 1000));
CREATE TABLE wallet_account.history (id text PRIMARY KEY, account_id text NOT NULL REFERENCES wallet_account.accounts(id) ON DELETE CASCADE, event_type text NOT NULL, message text NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX history_account_time ON wallet_account.history(account_id,created_at DESC,id);
CREATE TABLE wallet_account.identity_events (id text PRIMARY KEY);
CREATE TABLE wallet_account.deleted_accounts (id text PRIMARY KEY);

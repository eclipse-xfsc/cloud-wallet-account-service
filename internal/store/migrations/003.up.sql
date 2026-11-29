ALTER TABLE wallet_account.accounts ADD COLUMN tenant_id text CHECK (tenant_id <> '');

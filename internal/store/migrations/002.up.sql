CREATE TABLE wallet_account.account_keys (
 account_id text NOT NULL REFERENCES wallet_account.accounts(id) ON DELETE CASCADE,
 purpose text NOT NULL,
 generation integer NOT NULL CHECK(generation > 0),
 namespace text NOT NULL,
 key_name text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(account_id,purpose,generation)
);

CREATE TABLE budget.wallets (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    username        TEXT        NOT NULL REFERENCES auth.users (username) ON DELETE CASCADE,
    name            TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    opening_balance BIGINT      NOT NULL DEFAULT 0 CHECK (opening_balance BETWEEN -999999999999 AND 999999999999),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Also serves the per-User list and the ON DELETE CASCADE from auth.users.
CREATE UNIQUE INDEX wallets_username_name_key ON budget.wallets (username, lower(name));

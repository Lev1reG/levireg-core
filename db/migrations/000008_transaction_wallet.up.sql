-- Users with Transactions get a "Utama" Wallet; an existing one (any letter case) is reused.
INSERT INTO budget.wallets (username, name)
SELECT DISTINCT username, 'Utama' FROM budget.transactions
ON CONFLICT (username, lower(name)) DO NOTHING;

ALTER TABLE budget.transactions
    ADD COLUMN wallet_id UUID REFERENCES budget.wallets (id) ON DELETE RESTRICT;

UPDATE budget.transactions t SET wallet_id = w.id
FROM budget.wallets w
WHERE w.username = t.username AND lower(w.name) = 'utama';

ALTER TABLE budget.transactions ALTER COLUMN wallet_id SET NOT NULL;
-- Serves the wallet_id foreign key check (RESTRICT delete) and the balance sum.
CREATE INDEX transactions_wallet_idx ON budget.transactions (wallet_id);

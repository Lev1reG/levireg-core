-- Wallet balance derived from Transactions, never stored: it cannot drift and needs no locking.
CREATE VIEW budget.wallet_balances AS
SELECT w.id, w.username, w.name, w.opening_balance,
       (w.opening_balance + coalesce(sum(CASE c.direction WHEN 'income' THEN t.amount ELSE -t.amount END), 0))::bigint AS balance,
       w.created_at, w.updated_at
FROM budget.wallets w
LEFT JOIN budget.transactions t ON t.wallet_id = w.id
LEFT JOIN budget.categories c ON c.id = t.category_id
GROUP BY w.id;

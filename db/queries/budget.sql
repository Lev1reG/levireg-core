-- name: CreateCategory :one
INSERT INTO budget.categories (username, name, direction)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListCategories :many
SELECT * FROM budget.categories
WHERE username = $1
ORDER BY direction, lower(name), id;

-- name: UpdateCategory :one
UPDATE budget.categories
SET name = COALESCE(sqlc.narg(name), name),
    direction = COALESCE(sqlc.narg(direction), direction),
    updated_at = now()
WHERE id = $1 AND username = $2
RETURNING *;

-- name: DeleteCategory :execrows
DELETE FROM budget.categories WHERE id = $1 AND username = $2;

-- name: GetCategory :one
SELECT * FROM budget.categories WHERE id = $1 AND username = $2;

-- name: CreateTransaction :one
INSERT INTO budget.transactions (username, category_id, wallet_id, amount, transaction_date, note)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateTransaction :one
UPDATE budget.transactions
SET category_id = COALESCE(sqlc.narg(category_id), category_id),
    wallet_id = COALESCE(sqlc.narg(wallet_id), wallet_id),
    amount = COALESCE(sqlc.narg(amount), amount),
    transaction_date = COALESCE(sqlc.narg(transaction_date), transaction_date),
    note = CASE WHEN sqlc.arg(set_note)::bool THEN sqlc.narg(note) ELSE note END,
    updated_at = now()
WHERE id = $1 AND username = $2
RETURNING id;

-- name: GetTransaction :one
SELECT t.id, t.category_id, t.amount, t.transaction_date, t.note, t.created_at,
       c.name AS category_name, c.direction AS category_direction,
       t.wallet_id, w.name AS wallet_name
FROM budget.transactions t JOIN budget.categories c ON c.id = t.category_id
JOIN budget.wallets w ON w.id = t.wallet_id
WHERE t.id = $1 AND t.username = $2;

-- name: DeleteTransaction :execrows
DELETE FROM budget.transactions WHERE id = $1 AND username = $2;

-- name: ListTransactions :many
SELECT t.id, t.category_id, t.amount, t.transaction_date, t.note, t.created_at,
       c.name AS category_name, c.direction AS category_direction,
       t.wallet_id, w.name AS wallet_name
FROM budget.transactions t JOIN budget.categories c ON c.id = t.category_id
JOIN budget.wallets w ON w.id = t.wallet_id
WHERE t.username = $1
  AND t.transaction_date >= sqlc.arg(from_date) AND t.transaction_date < sqlc.arg(to_date)
  AND (sqlc.narg(category_id)::uuid IS NULL OR t.category_id = sqlc.narg(category_id))
  AND (sqlc.narg(wallet_id)::uuid IS NULL OR t.wallet_id = sqlc.narg(wallet_id))
ORDER BY t.transaction_date DESC, t.created_at DESC, t.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountTransactions :one
SELECT count(*) FROM budget.transactions t
WHERE t.username = $1
  AND t.transaction_date >= sqlc.arg(from_date) AND t.transaction_date < sqlc.arg(to_date)
  AND (sqlc.narg(category_id)::uuid IS NULL OR t.category_id = sqlc.narg(category_id))
  AND (sqlc.narg(wallet_id)::uuid IS NULL OR t.wallet_id = sqlc.narg(wallet_id));

-- name: MonthlySummary :many
SELECT c.id AS category_id, c.name AS category_name, c.direction AS category_direction,
       sum(t.amount)::bigint AS total
FROM budget.transactions t JOIN budget.categories c ON c.id = t.category_id
WHERE t.username = $1
  AND t.transaction_date >= sqlc.arg(from_date) AND t.transaction_date < sqlc.arg(to_date)
GROUP BY c.id, c.name, c.direction
ORDER BY total DESC, lower(c.name), c.id;

-- name: DailyTotals :many
SELECT t.transaction_date AS date,
       (coalesce(sum(t.amount) FILTER (WHERE c.direction = 'income'), 0))::bigint AS total_income,
       (coalesce(sum(t.amount) FILTER (WHERE c.direction = 'expense'), 0))::bigint AS total_expense
FROM budget.transactions t JOIN budget.categories c ON c.id = t.category_id
WHERE t.username = $1
  AND t.transaction_date >= sqlc.arg(from_date) AND t.transaction_date < sqlc.arg(to_date)
GROUP BY t.transaction_date
ORDER BY t.transaction_date DESC;

-- name: WalletTotals :many
SELECT w.id AS wallet_id, w.name AS wallet_name,
       (coalesce(sum(t.amount) FILTER (WHERE c.direction = 'income'), 0))::bigint AS total_income,
       (coalesce(sum(t.amount) FILTER (WHERE c.direction = 'expense'), 0))::bigint AS total_expense
FROM budget.transactions t
JOIN budget.categories c ON c.id = t.category_id
JOIN budget.wallets w ON w.id = t.wallet_id
WHERE t.username = $1
  AND t.transaction_date >= sqlc.arg(from_date) AND t.transaction_date < sqlc.arg(to_date)
GROUP BY w.id, w.name
ORDER BY lower(w.name), w.id;

-- name: CreateWallet :one
INSERT INTO budget.wallets (username, name, opening_balance)
VALUES ($1, $2, $3)
RETURNING id;

-- name: ListWallets :many
SELECT w.id, w.name, w.opening_balance, w.created_at,
       (w.opening_balance + coalesce(sum(CASE c.direction WHEN 'income' THEN t.amount ELSE -t.amount END), 0))::bigint AS balance
FROM budget.wallets w
LEFT JOIN budget.transactions t ON t.wallet_id = w.id
LEFT JOIN budget.categories c ON c.id = t.category_id
WHERE w.username = $1
GROUP BY w.id
ORDER BY lower(w.name), w.id;

-- name: GetWallet :one
SELECT w.id, w.name, w.opening_balance, w.created_at,
       (w.opening_balance + coalesce(sum(CASE c.direction WHEN 'income' THEN t.amount ELSE -t.amount END), 0))::bigint AS balance
FROM budget.wallets w
LEFT JOIN budget.transactions t ON t.wallet_id = w.id
LEFT JOIN budget.categories c ON c.id = t.category_id
WHERE w.id = $1 AND w.username = $2
GROUP BY w.id;

-- name: UpdateWallet :one
UPDATE budget.wallets
SET name = COALESCE(sqlc.narg(name), name),
    opening_balance = COALESCE(sqlc.narg(opening_balance), opening_balance),
    updated_at = now()
WHERE id = $1 AND username = $2
RETURNING id;

-- name: DeleteWallet :execrows
DELETE FROM budget.wallets WHERE id = $1 AND username = $2;

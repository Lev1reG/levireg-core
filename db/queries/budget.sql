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

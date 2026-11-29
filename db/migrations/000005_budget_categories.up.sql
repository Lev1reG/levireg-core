CREATE SCHEMA budget;

CREATE TABLE budget.categories (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    username   TEXT        NOT NULL REFERENCES auth.users (username) ON DELETE CASCADE,
    name       TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    direction  TEXT        NOT NULL CHECK (direction IN ('income', 'expense')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Also serves the per-User list and the ON DELETE CASCADE from auth.users.
CREATE UNIQUE INDEX categories_username_direction_name_key ON budget.categories (username, direction, lower(name));

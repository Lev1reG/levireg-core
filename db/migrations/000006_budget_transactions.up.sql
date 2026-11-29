CREATE TABLE budget.transactions (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    username         TEXT        NOT NULL REFERENCES auth.users (username) ON DELETE CASCADE,
    category_id      UUID        NOT NULL REFERENCES budget.categories (id) ON DELETE RESTRICT,
    amount           BIGINT      NOT NULL CHECK (amount BETWEEN 1 AND 999999999999),
    transaction_date DATE        NOT NULL,
    note             TEXT        CHECK (char_length(note) <= 255),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX transactions_user_date_idx ON budget.transactions (username, transaction_date DESC, created_at DESC, id DESC);
-- Serves the category_id foreign key checks (RESTRICT delete, direction guard).
CREATE INDEX transactions_category_idx ON budget.transactions (category_id);

-- A Category with Transactions cannot change Direction: their sign would flip.
-- The API maps its restrict_violation, like the RESTRICT foreign key's, to category_in_use.
CREATE FUNCTION budget.guard_category_direction() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM budget.transactions WHERE category_id = OLD.id) THEN
        RAISE EXCEPTION 'category % has transactions', OLD.id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER categories_direction_guard
    BEFORE UPDATE OF direction ON budget.categories
    FOR EACH ROW WHEN (OLD.direction IS DISTINCT FROM NEW.direction)
    EXECUTE FUNCTION budget.guard_category_direction();

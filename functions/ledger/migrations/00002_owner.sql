-- +goose Up
ALTER TABLE expenses ADD COLUMN user_id BIGINT;

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('public.users') IS NOT NULL THEN
        UPDATE expenses
        SET user_id = (SELECT MIN(id) FROM users)
        WHERE user_id IS NULL;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE expenses ALTER COLUMN user_id SET NOT NULL;
CREATE INDEX expenses_user_category_date_idx ON expenses (user_id, category, date);

ALTER TABLE budgets ADD COLUMN user_id BIGINT;

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('public.users') IS NOT NULL THEN
        UPDATE budgets
        SET user_id = (SELECT MIN(id) FROM users)
        WHERE user_id IS NULL;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE budgets ALTER COLUMN user_id SET NOT NULL;
ALTER TABLE budgets DROP CONSTRAINT IF EXISTS budgets_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_user_category_key UNIQUE (user_id, category);

-- +goose Down
ALTER TABLE budgets DROP CONSTRAINT IF EXISTS budgets_user_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_category_key UNIQUE (category);
ALTER TABLE budgets DROP COLUMN IF EXISTS user_id;
DROP INDEX IF EXISTS expenses_user_category_date_idx;
ALTER TABLE expenses DROP COLUMN IF EXISTS user_id;

-- +goose Up
CREATE TABLE users (
    id UUID PRIMARY KEY,
    email TEXT UNIQUE NOT NULL,
    password_hash BYTEA NOT NULL
);

ALTER TABLE budgets
    ADD COLUMN user_id UUID NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    DROP CONSTRAINT budgets_category_key,
    ADD UNIQUE (user_id, category);

ALTER TABLE expenses
    ADD COLUMN user_id UUID NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    ADD COLUMN request_id TEXT,
    ADD UNIQUE (user_id, request_id);

CREATE INDEX expenses_user_date_id_idx ON expenses (user_id, date DESC, id DESC);
CREATE INDEX expenses_user_category_idx ON expenses (user_id, category);

CREATE TABLE report_revisions (
    user_id UUID PRIMARY KEY,
    revision BIGINT NOT NULL
);

-- +goose Down
DROP TABLE report_revisions;
DROP INDEX expenses_user_category_idx;
DROP INDEX expenses_user_date_id_idx;
ALTER TABLE expenses DROP COLUMN request_id, DROP COLUMN user_id;
ALTER TABLE budgets ADD UNIQUE (category), DROP COLUMN user_id;
DROP TABLE users;

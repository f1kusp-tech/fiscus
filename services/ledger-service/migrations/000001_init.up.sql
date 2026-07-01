CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TYPE account_type AS ENUM (
    'checking',
    'savings',
    'credit',
    'cash',
    'investment'
);

CREATE TYPE transaction_type AS ENUM (
    'expense',
    'income',
    'transfer'
);

CREATE TYPE category_type AS ENUM (
    'income',
    'expense'
);

CREATE TABLE accounts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL,
    name                VARCHAR(100) NOT NULL,
    type                account_type NOT NULL,
    currency            CHAR(3) NOT NULL,
    initial_balance     BIGINT NOT NULL DEFAULT 0,
    current_balance     BIGINT NOT NULL DEFAULT 0,
    is_archived         BOOLEAN NOT NULL DEFAULT false,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,
    CONSTRAINT chk_accounts_initial_balance CHECK (initial_balance >= 0)
);

CREATE INDEX idx_accounts_user
    ON accounts (user_id)
    WHERE deleted_at IS NULL;

CREATE TABLE categories (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL,
    parent_id           UUID REFERENCES categories(id),
    name                VARCHAR(100) NOT NULL,
    type                category_type NOT NULL,
    icon                VARCHAR(50),
    color               CHAR(7),
    is_system           BOOLEAN NOT NULL DEFAULT false,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ
);

CREATE INDEX idx_categories_user
    ON categories (user_id)
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX idx_categories_user_name_active
    ON categories (user_id, LOWER(name), type)
    WHERE deleted_at IS NULL AND parent_id IS NULL;

CREATE TABLE transactions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL,
    account_id          UUID NOT NULL REFERENCES accounts(id),
    category_id         UUID REFERENCES categories(id),
    type                transaction_type NOT NULL,
    amount              BIGINT NOT NULL,
    currency            CHAR(3) NOT NULL,
    description         VARCHAR(500),
    notes               TEXT,
    transaction_date    DATE NOT NULL,
    transfer_pair_id    UUID,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,
    CONSTRAINT chk_transactions_amount CHECK (amount > 0)
);

CREATE INDEX idx_transactions_user_date
    ON transactions (user_id, transaction_date DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_transactions_account
    ON transactions (account_id)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_transactions_category
    ON transactions (category_id)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_transactions_transfer_pair
    ON transactions (transfer_pair_id)
    WHERE transfer_pair_id IS NOT NULL;

CREATE TABLE outbox (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id        UUID NOT NULL UNIQUE,
    event_type      VARCHAR(100) NOT NULL,
    payload         JSONB NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ
);

CREATE INDEX idx_outbox_unpublished
    ON outbox (created_at)
    WHERE published_at IS NULL;

CREATE TABLE processed_events (
    event_id        UUID PRIMARY KEY,
    event_type      VARCHAR(100) NOT NULL,
    processed_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

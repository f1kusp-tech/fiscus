CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TYPE period_type AS ENUM (
    'weekly',
    'monthly',
    'yearly'
);

CREATE TYPE budget_period_status AS ENUM (
    'active',
    'exceeded',
    'closed'
);

CREATE TABLE budgets (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                     UUID NOT NULL,
    category_id                 UUID NOT NULL,
    name                        VARCHAR(100) NOT NULL,
    amount_limit                BIGINT NOT NULL,
    currency                    CHAR(3) NOT NULL,
    period_type                 period_type NOT NULL DEFAULT 'monthly',
    start_date                  DATE NOT NULL,
    alert_threshold_percent     SMALLINT NOT NULL DEFAULT 80,
    is_active                   BOOLEAN NOT NULL DEFAULT true,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at                  TIMESTAMPTZ,
    CONSTRAINT chk_budgets_amount_limit CHECK (amount_limit > 0),
    CONSTRAINT chk_budgets_threshold CHECK (alert_threshold_percent BETWEEN 1 AND 100)
);

CREATE INDEX idx_budgets_user
    ON budgets (user_id)
    WHERE deleted_at IS NULL AND is_active = true;

CREATE INDEX idx_budgets_category
    ON budgets (category_id)
    WHERE deleted_at IS NULL AND is_active = true;

CREATE TABLE budget_periods (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_id           UUID NOT NULL REFERENCES budgets(id),
    period_start        DATE NOT NULL,
    period_end          DATE NOT NULL,
    spent_amount        BIGINT NOT NULL DEFAULT 0,
    limit_amount        BIGINT NOT NULL,
    status              budget_period_status NOT NULL DEFAULT 'active',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_budget_periods_dates CHECK (period_end >= period_start),
    CONSTRAINT chk_budget_periods_spent CHECK (spent_amount >= 0)
);

CREATE UNIQUE INDEX idx_budget_periods_unique
    ON budget_periods (budget_id, period_start);

CREATE INDEX idx_budget_periods_active
    ON budget_periods (budget_id, period_start, period_end)
    WHERE status = 'active';

CREATE TABLE budget_threshold_log (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_period_id    UUID NOT NULL REFERENCES budget_periods(id),
    threshold_percent   SMALLINT NOT NULL,
    triggered_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_budget_threshold_once UNIQUE (budget_period_id, threshold_percent)
);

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

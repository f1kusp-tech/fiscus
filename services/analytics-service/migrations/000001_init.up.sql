CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE monthly_summaries (
    user_id         UUID NOT NULL,
    year            SMALLINT NOT NULL,
    month           SMALLINT NOT NULL,
    currency        CHAR(3) NOT NULL,
    total_income    BIGINT NOT NULL DEFAULT 0,
    total_expense   BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, year, month, currency),
    CONSTRAINT chk_monthly_summaries_month CHECK (month BETWEEN 1 AND 12)
);

CREATE TABLE daily_summaries (
    user_id         UUID NOT NULL,
    summary_date    DATE NOT NULL,
    currency        CHAR(3) NOT NULL,
    total_income    BIGINT NOT NULL DEFAULT 0,
    total_expense   BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, summary_date, currency)
);

CREATE TABLE category_spending (
    user_id         UUID NOT NULL,
    category_id     UUID NOT NULL,
    period_start    DATE NOT NULL,
    period_end      DATE NOT NULL,
    currency        CHAR(3) NOT NULL,
    amount          BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, category_id, period_start, currency),
    CONSTRAINT chk_category_spending_amount CHECK (amount >= 0)
);

CREATE INDEX idx_category_spending_user_period
    ON category_spending (user_id, period_start, period_end);

CREATE TABLE account_balance_snapshots (
    user_id         UUID NOT NULL,
    account_id      UUID NOT NULL,
    snapshot_date   DATE NOT NULL,
    balance         BIGINT NOT NULL,
    currency        CHAR(3) NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, snapshot_date)
);

CREATE INDEX idx_balance_snapshots_user
    ON account_balance_snapshots (user_id, snapshot_date DESC);

CREATE TABLE accounts (
    account_id      UUID PRIMARY KEY,
    user_id         UUID NOT NULL,
    account_type    VARCHAR(20) NOT NULL,
    currency        CHAR(3) NOT NULL,
    current_balance BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_accounts_user ON accounts (user_id);

CREATE TABLE processed_events (
    event_id        UUID PRIMARY KEY,
    event_type      VARCHAR(100) NOT NULL,
    processed_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

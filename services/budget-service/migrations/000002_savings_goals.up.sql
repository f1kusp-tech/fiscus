CREATE TABLE savings_goals (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                     UUID NOT NULL,
    account_id                  UUID NOT NULL,
    name                        VARCHAR(100) NOT NULL,
    target_amount               BIGINT NOT NULL,
    saved_amount                BIGINT NOT NULL DEFAULT 0,
    currency                    CHAR(3) NOT NULL,
    start_date                  DATE NOT NULL,
    deadline                    DATE,
    alert_threshold_percent     SMALLINT NOT NULL DEFAULT 80,
    is_active                   BOOLEAN NOT NULL DEFAULT true,
    is_completed                BOOLEAN NOT NULL DEFAULT false,
    completed_at                TIMESTAMPTZ,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at                  TIMESTAMPTZ,
    CONSTRAINT chk_goals_target CHECK (target_amount > 0),
    CONSTRAINT chk_goals_saved CHECK (saved_amount >= 0),
    CONSTRAINT chk_goals_threshold CHECK (alert_threshold_percent BETWEEN 1 AND 100)
);

CREATE INDEX idx_savings_goals_user
    ON savings_goals (user_id)
    WHERE deleted_at IS NULL AND is_active = true;

CREATE INDEX idx_savings_goals_account
    ON savings_goals (account_id)
    WHERE deleted_at IS NULL AND is_active = true;

CREATE TABLE goal_milestone_log (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    goal_id             UUID NOT NULL REFERENCES savings_goals(id),
    threshold_percent   SMALLINT NOT NULL,
    triggered_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_goal_milestone_once UNIQUE (goal_id, threshold_percent)
);

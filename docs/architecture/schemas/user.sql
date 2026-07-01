CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE profiles (
    user_id             UUID PRIMARY KEY,
    display_name        VARCHAR(100),
    avatar_url          TEXT,
    timezone            VARCHAR(50) NOT NULL DEFAULT 'UTC',
    default_currency    CHAR(3) NOT NULL DEFAULT 'USD',
    locale              VARCHAR(10) NOT NULL DEFAULT 'en',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ
);

CREATE TABLE user_settings (
    user_id                     UUID PRIMARY KEY REFERENCES profiles(user_id),
    email_notifications         BOOLEAN NOT NULL DEFAULT true,
    budget_alert_notifications  BOOLEAN NOT NULL DEFAULT true,
    weekly_summary              BOOLEAN NOT NULL DEFAULT true,
    theme                       VARCHAR(10) NOT NULL DEFAULT 'system',
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE processed_events (
    event_id        UUID PRIMARY KEY,
    event_type      VARCHAR(100) NOT NULL,
    processed_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_processed_events_type
    ON processed_events (event_type, processed_at);

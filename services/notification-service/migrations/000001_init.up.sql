CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TYPE notification_type AS ENUM (
    'welcome',
    'budget_threshold',
    'budget_exceeded',
    'weekly_summary'
);

CREATE TYPE notification_channel AS ENUM (
    'in_app',
    'email'
);

CREATE TYPE delivery_status AS ENUM (
    'pending',
    'sent',
    'failed'
);

CREATE TABLE notifications (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL,
    type            notification_type NOT NULL,
    title           VARCHAR(200) NOT NULL,
    body            TEXT NOT NULL,
    metadata        JSONB,
    is_read         BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at         TIMESTAMPTZ
);

CREATE INDEX idx_notifications_user_unread
    ON notifications (user_id, created_at DESC)
    WHERE is_read = false;

CREATE INDEX idx_notifications_user_all
    ON notifications (user_id, created_at DESC);

CREATE TABLE notification_preferences (
    user_id                 UUID PRIMARY KEY,
    in_app_enabled          BOOLEAN NOT NULL DEFAULT true,
    email_enabled           BOOLEAN NOT NULL DEFAULT true,
    budget_alerts           BOOLEAN NOT NULL DEFAULT true,
    weekly_summary          BOOLEAN NOT NULL DEFAULT true,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE delivery_log (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    notification_id     UUID REFERENCES notifications(id),
    user_id             UUID NOT NULL,
    channel             notification_channel NOT NULL,
    status              delivery_status NOT NULL DEFAULT 'pending',
    error_message       TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at             TIMESTAMPTZ
);

CREATE INDEX idx_delivery_log_pending
    ON delivery_log (created_at)
    WHERE status = 'pending';

CREATE TABLE processed_events (
    event_id        UUID PRIMARY KEY,
    event_type      VARCHAR(100) NOT NULL,
    processed_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

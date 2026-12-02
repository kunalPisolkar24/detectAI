CREATE TABLE IF NOT EXISTS payment_events (
    event_id        text PRIMARY KEY,
    environment     text NOT NULL CHECK (environment IN ('sandbox', 'production')),
    event_type      text NOT NULL,
    occurred_at     timestamptz NOT NULL,
    notification_id text,
    source          text NOT NULL DEFAULT 'paddle',
    user_id         uuid REFERENCES users(id) ON DELETE SET NULL,
    customer_id     text,
    subscription_id text,
    transaction_id  text,
    payload         jsonb NOT NULL,
    status          text NOT NULL CHECK (status IN
                        ('received', 'orphan', 'failed', 'applied', 'stale', 'ignored')),
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    claimed_at      timestamptz,
    last_error      text,
    applied_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS payment_events_sweep_idx
    ON payment_events (status, next_attempt_at)
    WHERE status IN ('received', 'orphan', 'failed');

CREATE INDEX IF NOT EXISTS payment_events_subscription_idx
    ON payment_events (environment, subscription_id, occurred_at);

CREATE INDEX IF NOT EXISTS payment_events_customer_idx
    ON payment_events (environment, customer_id);

CREATE INDEX IF NOT EXISTS payment_events_retention_idx
    ON payment_events (created_at)
    WHERE status IN ('applied', 'stale', 'ignored');

CREATE TABLE IF NOT EXISTS payment_subscriptions (
    environment            text NOT NULL CHECK (environment IN ('sandbox', 'production')),
    subscription_id        text NOT NULL,
    user_id                uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    customer_id            text,
    address_id             text,
    transaction_id         text,
    status                 text NOT NULL,
    price_id               text,
    scheduled_action       text CHECK (scheduled_action IN ('cancel', 'pause', 'resume')),
    scheduled_effective_at timestamptz,
    cancel_requested_at    timestamptz,
    current_period_start   timestamptz,
    current_period_end     timestamptz,
    next_billed_at         timestamptz,
    canceled_at            timestamptz,
    last_event_id          text NOT NULL,
    last_occurred_at       timestamptz NOT NULL,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (environment, subscription_id)
);

CREATE INDEX IF NOT EXISTS payment_subscriptions_user_idx
    ON payment_subscriptions (user_id);

CREATE INDEX IF NOT EXISTS payment_subscriptions_customer_idx
    ON payment_subscriptions (environment, customer_id);

CREATE INDEX IF NOT EXISTS payment_subscriptions_sweep_idx
    ON payment_subscriptions (environment, status, scheduled_effective_at);

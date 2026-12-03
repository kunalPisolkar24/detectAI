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

CREATE OR REPLACE FUNCTION payment_subscriptions_upsert(
    p_environment text,
    p_subscription_id text,
    p_user_id uuid,
    p_customer_id text,
    p_address_id text,
    p_transaction_id text,
    p_status text,
    p_price_id text,
    p_scheduled_action text,
    p_scheduled_effective_at timestamptz,
    p_cancel_requested_at timestamptz,
    p_current_period_start timestamptz,
    p_current_period_end timestamptz,
    p_next_billed_at timestamptz,
    p_canceled_at timestamptz,
    p_last_event_id text,
    p_last_occurred_at timestamptz
) RETURNS void LANGUAGE sql AS $$
    INSERT INTO payment_subscriptions (
        environment, subscription_id, user_id, customer_id, address_id, transaction_id,
        status, price_id, scheduled_action, scheduled_effective_at, cancel_requested_at,
        current_period_start, current_period_end, next_billed_at, canceled_at,
        last_event_id, last_occurred_at
    )
    VALUES (
        p_environment, p_subscription_id, p_user_id, p_customer_id, p_address_id,
        p_transaction_id, p_status, p_price_id, p_scheduled_action, p_scheduled_effective_at,
        p_cancel_requested_at, p_current_period_start, p_current_period_end, p_next_billed_at,
        p_canceled_at, p_last_event_id, p_last_occurred_at
    )
    ON CONFLICT (environment, subscription_id) DO UPDATE
    SET user_id = excluded.user_id,
        customer_id = excluded.customer_id,
        address_id = excluded.address_id,
        transaction_id = excluded.transaction_id,
        status = excluded.status,
        price_id = excluded.price_id,
        scheduled_action = excluded.scheduled_action,
        scheduled_effective_at = excluded.scheduled_effective_at,
        cancel_requested_at = excluded.cancel_requested_at,
        current_period_start = excluded.current_period_start,
        current_period_end = excluded.current_period_end,
        next_billed_at = excluded.next_billed_at,
        canceled_at = excluded.canceled_at,
        last_event_id = excluded.last_event_id,
        last_occurred_at = excluded.last_occurred_at,
        updated_at = now();
$$;

CREATE OR REPLACE FUNCTION payment_subscriptions_get(p_environment text, p_subscription_id text)
RETURNS TABLE (
    environment text,
    subscription_id text,
    user_id uuid,
    customer_id text,
    address_id text,
    transaction_id text,
    status text,
    price_id text,
    scheduled_action text,
    scheduled_effective_at timestamptz,
    cancel_requested_at timestamptz,
    current_period_start timestamptz,
    current_period_end timestamptz,
    next_billed_at timestamptz,
    canceled_at timestamptz,
    last_event_id text,
    last_occurred_at timestamptz,
    created_at timestamptz,
    updated_at timestamptz
) LANGUAGE sql AS $$
    SELECT s.environment, s.subscription_id, s.user_id, s.customer_id, s.address_id,
           s.transaction_id, s.status, s.price_id, s.scheduled_action, s.scheduled_effective_at,
           s.cancel_requested_at, s.current_period_start, s.current_period_end, s.next_billed_at,
           s.canceled_at, s.last_event_id, s.last_occurred_at, s.created_at, s.updated_at
    FROM payment_subscriptions s
    WHERE s.environment = p_environment AND s.subscription_id = p_subscription_id;
$$;

CREATE OR REPLACE FUNCTION payment_subscriptions_for_user(p_user_id uuid)
RETURNS TABLE (
    environment text,
    subscription_id text,
    user_id uuid,
    customer_id text,
    address_id text,
    transaction_id text,
    status text,
    price_id text,
    scheduled_action text,
    scheduled_effective_at timestamptz,
    cancel_requested_at timestamptz,
    current_period_start timestamptz,
    current_period_end timestamptz,
    next_billed_at timestamptz,
    canceled_at timestamptz,
    last_event_id text,
    last_occurred_at timestamptz,
    created_at timestamptz,
    updated_at timestamptz
) LANGUAGE sql AS $$
    SELECT s.environment, s.subscription_id, s.user_id, s.customer_id, s.address_id,
           s.transaction_id, s.status, s.price_id, s.scheduled_action, s.scheduled_effective_at,
           s.cancel_requested_at, s.current_period_start, s.current_period_end, s.next_billed_at,
           s.canceled_at, s.last_event_id, s.last_occurred_at, s.created_at, s.updated_at
    FROM payment_subscriptions s
    WHERE s.user_id = p_user_id;
$$;

CREATE OR REPLACE FUNCTION payment_subscriptions_due(
    p_environment text,
    p_sweep_time timestamptz,
    p_limit integer
)
RETURNS TABLE (
    environment text,
    subscription_id text,
    user_id uuid,
    customer_id text,
    address_id text,
    transaction_id text,
    status text,
    price_id text,
    scheduled_action text,
    scheduled_effective_at timestamptz,
    cancel_requested_at timestamptz,
    current_period_start timestamptz,
    current_period_end timestamptz,
    next_billed_at timestamptz,
    canceled_at timestamptz,
    last_event_id text,
    last_occurred_at timestamptz,
    created_at timestamptz,
    updated_at timestamptz
) LANGUAGE sql AS $$
    SELECT s.environment, s.subscription_id, s.user_id, s.customer_id, s.address_id,
           s.transaction_id, s.status, s.price_id, s.scheduled_action, s.scheduled_effective_at,
           s.cancel_requested_at, s.current_period_start, s.current_period_end, s.next_billed_at,
           s.canceled_at, s.last_event_id, s.last_occurred_at, s.created_at, s.updated_at
    FROM payment_subscriptions s
    WHERE s.environment = p_environment
      AND s.status IN ('active', 'trialing', 'past_due', 'paused')
      AND s.current_period_end IS NOT NULL
      AND s.current_period_end < p_sweep_time
    ORDER BY s.current_period_end
    LIMIT LEAST(GREATEST(p_limit, 1), 10000)
    FOR UPDATE OF s SKIP LOCKED;
$$;

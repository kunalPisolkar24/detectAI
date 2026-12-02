CREATE TABLE IF NOT EXISTS payment_customers (
    environment      text NOT NULL CHECK (environment IN ('sandbox', 'production')),
    customer_id      text NOT NULL,
    user_id          uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    email            text,
    status           text,
    last_event_id    text NOT NULL,
    last_occurred_at timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (environment, customer_id),
    CONSTRAINT payment_customers_user_key UNIQUE (environment, user_id)
);

CREATE INDEX IF NOT EXISTS payment_customers_user_idx
    ON payment_customers (user_id);

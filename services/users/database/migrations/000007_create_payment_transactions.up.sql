CREATE TABLE IF NOT EXISTS payment_transactions (
    environment      text NOT NULL CHECK (environment IN ('sandbox', 'production')),
    transaction_id   text NOT NULL,
    user_id          uuid REFERENCES users(id) ON DELETE RESTRICT,
    subscription_id  text,
    customer_id      text,
    address_id       text,
    status           text NOT NULL,
    origin           text,
    invoice_number   text,
    currency_code    text NOT NULL,
    subtotal_minor   bigint NOT NULL,
    discount_minor   bigint NOT NULL,
    tax_minor        bigint NOT NULL,
    total_minor      bigint NOT NULL,
    balance_minor    bigint,
    fee_minor        bigint,
    earnings_minor   bigint,
    billed_at        timestamptz,
    last_event_id    text NOT NULL,
    last_occurred_at timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (environment, transaction_id)
);

CREATE INDEX IF NOT EXISTS payment_transactions_user_idx
    ON payment_transactions (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS payment_transactions_subscription_idx
    ON payment_transactions (environment, subscription_id);

CREATE INDEX IF NOT EXISTS payment_transactions_customer_idx
    ON payment_transactions (environment, customer_id);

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

CREATE OR REPLACE FUNCTION payment_transactions_upsert(
    p_environment text,
    p_transaction_id text,
    p_user_id uuid,
    p_subscription_id text,
    p_customer_id text,
    p_address_id text,
    p_status text,
    p_origin text,
    p_invoice_number text,
    p_currency_code text,
    p_subtotal_minor bigint,
    p_discount_minor bigint,
    p_tax_minor bigint,
    p_total_minor bigint,
    p_balance_minor bigint,
    p_fee_minor bigint,
    p_earnings_minor bigint,
    p_billed_at timestamptz,
    p_last_event_id text,
    p_last_occurred_at timestamptz
) RETURNS void LANGUAGE sql AS $$
    INSERT INTO payment_transactions (
        environment, transaction_id, user_id, subscription_id, customer_id, address_id,
        status, origin, invoice_number, currency_code, subtotal_minor, discount_minor,
        tax_minor, total_minor, balance_minor, fee_minor, earnings_minor, billed_at,
        last_event_id, last_occurred_at
    )
    VALUES (
        p_environment, p_transaction_id, p_user_id, p_subscription_id, p_customer_id,
        p_address_id, p_status, p_origin, p_invoice_number, p_currency_code,
        p_subtotal_minor, p_discount_minor, p_tax_minor, p_total_minor, p_balance_minor,
        p_fee_minor, p_earnings_minor, p_billed_at, p_last_event_id, p_last_occurred_at
    )
    ON CONFLICT (environment, transaction_id) DO UPDATE
    SET user_id = excluded.user_id,
        subscription_id = excluded.subscription_id,
        customer_id = excluded.customer_id,
        address_id = excluded.address_id,
        status = excluded.status,
        origin = excluded.origin,
        invoice_number = excluded.invoice_number,
        currency_code = excluded.currency_code,
        subtotal_minor = excluded.subtotal_minor,
        discount_minor = excluded.discount_minor,
        tax_minor = excluded.tax_minor,
        total_minor = excluded.total_minor,
        balance_minor = excluded.balance_minor,
        fee_minor = excluded.fee_minor,
        earnings_minor = excluded.earnings_minor,
        billed_at = excluded.billed_at,
        last_event_id = excluded.last_event_id,
        last_occurred_at = excluded.last_occurred_at,
        updated_at = now();
$$;

CREATE OR REPLACE FUNCTION payment_transactions_get(p_environment text, p_transaction_id text)
RETURNS TABLE (
    environment text,
    transaction_id text,
    user_id uuid,
    subscription_id text,
    customer_id text,
    address_id text,
    status text,
    origin text,
    invoice_number text,
    currency_code text,
    subtotal_minor bigint,
    discount_minor bigint,
    tax_minor bigint,
    total_minor bigint,
    balance_minor bigint,
    fee_minor bigint,
    earnings_minor bigint,
    billed_at timestamptz,
    last_event_id text,
    last_occurred_at timestamptz,
    created_at timestamptz,
    updated_at timestamptz
) LANGUAGE sql AS $$
    SELECT t.environment, t.transaction_id, t.user_id, t.subscription_id, t.customer_id,
           t.address_id, t.status, t.origin, t.invoice_number, t.currency_code,
           t.subtotal_minor, t.discount_minor, t.tax_minor, t.total_minor, t.balance_minor,
           t.fee_minor, t.earnings_minor, t.billed_at, t.last_event_id, t.last_occurred_at,
           t.created_at, t.updated_at
    FROM payment_transactions t
    WHERE t.environment = p_environment AND t.transaction_id = p_transaction_id;
$$;

CREATE OR REPLACE FUNCTION payment_transactions_for_user(p_user_id uuid, p_limit integer)
RETURNS TABLE (
    environment text,
    transaction_id text,
    user_id uuid,
    subscription_id text,
    customer_id text,
    address_id text,
    status text,
    origin text,
    invoice_number text,
    currency_code text,
    subtotal_minor bigint,
    discount_minor bigint,
    tax_minor bigint,
    total_minor bigint,
    balance_minor bigint,
    fee_minor bigint,
    earnings_minor bigint,
    billed_at timestamptz,
    last_event_id text,
    last_occurred_at timestamptz,
    created_at timestamptz,
    updated_at timestamptz
) LANGUAGE sql AS $$
    SELECT t.environment, t.transaction_id, t.user_id, t.subscription_id, t.customer_id,
           t.address_id, t.status, t.origin, t.invoice_number, t.currency_code,
           t.subtotal_minor, t.discount_minor, t.tax_minor, t.total_minor, t.balance_minor,
           t.fee_minor, t.earnings_minor, t.billed_at, t.last_event_id, t.last_occurred_at,
           t.created_at, t.updated_at
    FROM payment_transactions t
    WHERE t.user_id = p_user_id
    ORDER BY t.created_at DESC
    LIMIT LEAST(GREATEST(p_limit, 1), 10000);
$$;

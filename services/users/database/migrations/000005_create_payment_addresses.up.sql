CREATE TABLE IF NOT EXISTS payment_addresses (
    environment      text NOT NULL CHECK (environment IN ('sandbox', 'production')),
    address_id       text NOT NULL,
    customer_id      text NOT NULL,
    country_code     text NOT NULL,
    region           text,
    city             text,
    postal_code      text,
    description      text,
    status           text,
    last_event_id    text NOT NULL,
    last_occurred_at timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (environment, address_id)
);

CREATE INDEX IF NOT EXISTS payment_addresses_customer_idx
    ON payment_addresses (environment, customer_id);

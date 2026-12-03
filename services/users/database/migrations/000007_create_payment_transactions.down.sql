DROP FUNCTION IF EXISTS payment_transactions_for_user(uuid, integer);
DROP FUNCTION IF EXISTS payment_transactions_get(text, text);
DROP FUNCTION IF EXISTS payment_transactions_upsert(text, text, uuid, text, text, text, text, text, text, text, bigint, bigint, bigint, bigint, bigint, bigint, bigint, timestamptz, text, timestamptz);

DROP TABLE IF EXISTS payment_transactions;

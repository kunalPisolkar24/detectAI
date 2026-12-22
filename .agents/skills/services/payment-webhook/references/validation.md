# Validation: bounded read, signature, envelope, and event parse

Use this file for admission decisions. Admission runs bound, then signature, then envelope. One delivery earns at most one rejection.

## Gate order

`internal/handlers/paddle/handler.go` performs these steps in order:

1. Read the body under the bound.
2. Verify `Paddle-Signature` over the raw body.
3. Check the envelope.
4. Parse event metadata and record the received verdict.
5. Publish once. See [delivery](delivery.md) for the publish contract.

An oversize body answers 413 with a garbage signature. An envelope violation with a bad signature answers 401. Preserve both orderings in tests.

## Bounded read

- Read at most bound + 1 bytes. One byte past the bound proves the breach. Exactly the bound is legal.
- Test the buffered length before the read error. An oversize body answers 413 even when the stream also fails.
- Stop at the detection window. Do not drain the excess bytes from the request stream.
- Answer a read error below the bound as 400 `request body is unreadable`.
- Answer oversize as 413 naming the effective bound. The router clamps the bound; the handler names the clamped value.

## Signature

- Parse exactly two `;` segments. Accept `ts` and `h1` in either order.
- Reject duplicate keys, a third segment, an empty key, an empty value, a non-digit `ts`, and an `h1` that is not exactly 64 lowercase hex characters.
- Parse `ts` as an integer epoch. Reject the signature when the absolute age exceeds 5 minutes. The exact boundary second passes.
- Frame the HMAC input with the literal `ts` string: `"<ts>:<raw-body>"`. A zero-padded `ts` stays zero-padded in the frame. Never reformat `ts` through the parsed integer.
- Compute HMAC-SHA256 with `PADDLE_WEBHOOK_SECRET`. Compare hex digests with `hmac.Equal`.
- Collapse every failure class — missing, malformed, stale, future-dated, tampered, wrong secret, empty configured secret — into one sentinel.
- Answer every signature failure with the identical 401 body `{"error":"unauthorized"}`. Set no `WWW-Authenticate` header. Log the verdict class only; log no header value and no signature.
- Check freshness before the digest compare. A stale, correctly signed delivery still fails.

## Envelope

- Require four fields with substance: `event_id`, `event_type`, `occurred_at`, `data`.
- Treat absent, blank-after-trim, `null`, and mistyped string fields identically. Each failure names its own field.
- Require `occurred_at` to parse as RFC3339 with a zone. Fractional seconds pass. A naive timestamp fails.
- Require `data` to be a non-null JSON object. `{}` passes. `null`, an array, a string, and a number fail.
- Report a body that is not a JSON object as missing `["payload"]`.
- Sort `Missing` alphabetically. The response lists the sorted fields. The metric `reason` is the comma-joined sorted list.
- Answer envelope failure as 422 naming the missing fields. Set no `Retry-After` header. Publish nothing.

## Advisories

- Compute advisories only when no field is missing.
- Advise `notification_id` when the field is absent, blank, null, or mistyped. Record a counter. Never reject.
- Advise `addressable_id` when `events.ParseEvent` resolves neither a subscription id nor a customer id. Record a counter. Never reject.
- Sort advisories. Record one envelope-advisory counter increment per advisory on a queued delivery.

## Event parse facts that constrain change

- `ParseEvent` returns type `unknown` and zero extracted fields when unmarshal fails on any known field. A string `custom_data` defeats the full parse. The delivery still queues: its `event_id` attribute is omitted and its dedup ID falls back to the body hash. See [delivery](delivery.md).
- Prefer an explicit `subscription_id`, `customer_id`, or `transaction_id` field over the `data.id` prefix. Match `sub_`, `ctm_`, and `txn_` prefixes on `data.id` only when the explicit field is absent.
- Read `user_id` only from a string `data.custom_data.user_id`. A non-string value yields an empty user id.
- Map a blank-after-trim `event_type` to `unknown`. Return any other `event_type` raw and untrimmed.
- Novel `event_type` values pass the gate, including the literal `unknown`.

## Authority rules

- `Content-Type` grants nothing. The gate reads the raw body and `Paddle-Signature` only.
- Values inside `data` gain no authority from the envelope. The envelope checks presence and type only; interpretation belongs to the worker.

## Status map for admission verdicts

| Verdict | Status | Body rule |
|---|---|---|
| Body unreadable below the bound | 400 | `request body is unreadable` |
| Body over the bound | 413 | Names the effective bound in bytes |
| Signature failure, any class | 401 | `unauthorized`, identical for every class |
| Envelope failure | 422 | Names every missing field, sorted |
| Publish result | 200, 503, or 500 | See [delivery](delivery.md) |

[Back to the briefing](../SKILL.md)

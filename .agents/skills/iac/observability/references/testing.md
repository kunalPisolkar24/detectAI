# Testing: mocked dashboard and policy tests

Use this file to know what the gate proves and what to update when adding a board or policy.

## Gate

```sh
cd iac/observability
make fmt init validate test
```

Offline only — no plane, no credentials, no network. This is exactly what CI runs on PRs and pushes touching `observability/**`. Never leave it red.

## What the tests assert

`tests/dashboards.tftest.hcl` (mocked provider):

- total board count (18)
- twin parity: same pages, same panel counts, same panel coverage, prod vs dev
- exact title order for web / payment-webhook / chats; workers may swap prod's "Paddle API latency and cancels" for the rig's "Cancel events/min" on its Payments page — a deliberate deviation documented by assertion, not by editing only one template
- layout invariants (full-width tables, side-by-side chart pairs)

`tests/policies.tftest.hcl` (mocked provider):

- nine policies, environment-suffixed names (`detectai-web-prod`, `detectai-payment-webhook-prod`, `detectai-users-prod`, …)
- the planned email workflow (`detectai-email-all-prod`)

## Update rules

- Add a board: update counts and the twin-parity lists in `dashboards.tftest.hcl`; panel changes go on both templates or the gate fails.
- Add a policy area: update `policies.tftest.hcl` per the new area.
- A deliberate prod/dev difference: add the assertion that documents it (the workers Payments swap is the pattern). Silent drift is not allowed.

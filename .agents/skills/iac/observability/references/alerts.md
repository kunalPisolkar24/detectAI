# Alerts: policies, conditions, notifications

Use this file to add or change an alert.

## Policies

`alerts/shared.tf` maps area → policy (`detectai-<area>-<environment>`, incident preference `PER_CONDITION`). 9 areas:

`web`, `payment_webhook`, `workers`, `inference`, `document_parser`, `chats`, `scheduler`, `users`, `pipeline`.

Conditions reference their policy by `newrelic_alert_policy.area["<area>"].id`.

## Conditions

One static NRQL condition per `modules/alert-condition` call site; 19 total. Per-area files: `web.tf` (2), `payment-webhook.tf` (2), `workers.tf` (2), `inference.tf` (2), `document-parser.tf` (4), `chats.tf` (1), `scheduler.tf` (2), `users.tf` (3), `pipeline.tf` (1).

The shared shape is fixed in the module — 60s `aggregation_window`, `event_flow`, `aggregation_delay = 120`. Do not vary it per condition. Variation lives only in the call site:

| Input | Rule |
|---|---|
| `query` | always filters `deployment.environment = '${var.environment}'` so load-rig runs never page |
| `critical` / `warning` | `{operator, threshold, duration, occurrences}`; critical-only is the norm, some pair a warning first (e.g. parser p95 warns >2000ms, critical >3000ms; web 5xx share critical >2% for 300s) |
| `fill` | optional static `fill_value` for sparse series |

## Notifications

Email only: one destination + channel, one workflow (`detectai-email-all-<environment>`) filtering `labels.policyIds` to every policy in `local.area_policies`, subject `DetectAI {{accountName}}: {{conditionName}} ({{priority}})`, recipient `var.alert_email`.

- Adding a condition: no notification change.
- Adding a policy area: add it to `local.area_policies` so the workflow covers it.

What each policy watches, with thresholds: `docs/services/<area>.md` (note `payment_webhook`/`document_parser` map to `payment-webhook.md`/`document-parser.md`).

## Test

`tests/policies.tftest.hcl` asserts nine policies, environment-suffixed names (`detectai-web-prod`), and the workflow name. Run `make test` after any alerts change.

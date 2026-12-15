# Architecture: placement

Use this file to decide where a new board, panel, or alert belongs.

## Placement rules

| Thing | Goes in |
|---|---|
| Board JSON | `terraform/dashboards/<name>/prod.tftpl` **and** `dev.tftpl` (dev twins mirror prod panel-for-panel) |
| Board wiring | `terraform/dashboards/<name>.tf` — one `modules/dashboard` call per board (prod + dev) |
| Alert policy | `terraform/alerts/shared.tf`, `local.area_policies` (area → policy) |
| Alert condition | `terraform/alerts/<area>.tf` — one `modules/alert-condition` call |
| Email routing | `terraform/alerts/notifications.tf` — only when adding a policy area |
| Board tour | `iac/observability/docs/services/<name>.md` |
| Counts/parity assertions | `terraform/tests/dashboards.tftest.hcl`, `policies.tftest.hcl` |

Nothing reaches into `iac/infra/terraform` or service code from here. Prod-only boards (`overview`, `datastores`) have a single `.tftpl` and no dev call.

## Board wiring pattern

`dashboards/web.tf` — the twin (`web_dev`) points at `web/dev.tftpl`, which takes only `account_id` (the `dev` environment is hardcoded in its JSON), and sets `env = "dev"`:

```hcl
module "web" {
  source = "../modules/dashboard"

  account_id = var.account_id
  json = templatefile("${path.module}/web/prod.tftpl", {
    account_id  = var.account_id
    environment = var.environment
  })
  scope = "web"
  kind  = "service-dashboard"
  env   = var.environment
}
```

`modules/dashboard` wraps `newrelic_one_dashboard_json` + `newrelic_entity_tags` (tags: `team=detectai`, `managed-by=terraform`, `service`, `env`, `kind`).

## Boards

Prod (10): `overview`, `datastores`, `web`, `payment-webhook`, `workers`, `inference`, `document-parser`, `chats`, `scheduler`, `users`. Dev twins (8): all but `overview`/`datastores`. 18 total, asserted in `tests/dashboards.tftest.hcl`. Tours: `docs/services/<name>.md`.

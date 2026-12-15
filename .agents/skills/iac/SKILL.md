---
name: iac
description: DetectAI's IaC — the three Terraform roots under iac/ driven by Orbit (repo-root orbit.yaml): iac/infra (shared fabrics: SQS queues, ElastiCache Redis, MongoDB Atlas Free, Aurora, plus local Docker twins), iac/observability (New Relic EU dashboards and alerts as code, and how telemetry reaches them), and iac/config (the per-service Secrets Manager blob + SSM config seeding). Use when working anywhere in that tree — driver-supplied fabric ledgers, envs/.env values and the plane switch, terraform modules and mocked contract tests, the offline make targets, ElasticMQ/MongoDB/Redis/Postgres compose twins, boards/panels/NRQL/alerts, the telemetry pipeline and its labels, state recovery, or seeding a service's config planes. For the Orbit driver, carrier, sessions, or verbs themselves, use tools/orbit; for a service's runtime env, compose files, or OTel instrumentation, use that service's skill.
---

# IaC — fabrics, dashboards, and config planes as code

Three Terraform roots under `iac/`, each its own Orbit layer/stack in
repo-root `orbit.yaml`, with its own state bucket and seeder role. They are
separate on purpose: destroying a datastore must not take the boards with it,
and a config-root change lands on every service at once. One driver pattern
serves all three — Orbit supplies shape and plane values, the roots plan
them, and nothing here is applied by hand.

Current shape: `iac/infra` supplies four ledgers to four count-gated modules;
`iac/observability` publishes 18 boards (10 prod + 8 dev twins), 9 alert
policies with 19 conditions, and one email workflow to New Relic **EU**
(`one.eu.newrelic.com`); `iac/config` is one root instantiated once per
service stack. Canonical docs live in each root's `docs/`.

## Map

```text
iac/
├── infra/
│   ├── envs/.env              gitignored values from .env.example (plane-specific)
│   ├── terraform/             ledgers → modules/ queues / elasticache / atlas / aurora
│   │                          tests/ mocked contract test per fabric
│   ├── docker/                local twins: elasticmq (+UI) / mongo / redis / postgres
│   ├── Makefile               offline gate only: env, fmt, init, validate, test
│   └── docs/                  canonical docs for the fabrics
├── observability/
│   ├── envs/.env              Orbit's values file (NEW_RELIC_API_KEY: a User NRAK- key)
│   ├── terraform/             dashboards/ (<name>.tf + <name>/{prod,dev}.tftpl)
│   │                          alerts/    (shared.tf policies, <area>.tf conditions)
│   │                          modules/   dashboard / alert-condition
│   │                          tests/     mocked tests — the same gate CI runs
│   ├── Makefile               offline gate only; live verbs run through Orbit
│   └── docs/                  canonical docs, per-board tours, runbooks
├── config/
│   ├── terraform/             main.tf blob + SSM seeding; tests/plane.tftest.hcl
│   ├── Makefile               offline gate; values are driver-supplied, none here
│   └── README.md              root overview
└── (declaration: repo-root orbit.yaml — infra, observability, and per-service stacks)
```

## Shared rules — every root

- **Offline gate per root:** `cd iac/<root> && make fmt init validate test` —
  no plane, no credentials, no network. `init` clears the recorded backend
  first, then initializes with `-backend=false`. The gate is the PR gate:
  `dev` runs no CI, so never leave it red.
- **Live verbs run through Orbit only**, from `tools/orbit` (`go run
  ./cmd/orbit check|plan|apply|destroy --plane floci|aws <stack>`; the TUI
  drives the same verbs). Every root uses a partial S3 backend the driver
  composes — a bare plane `init` is invalid. Never hand-run terraform
  against a plane.
- **Planes:** `--plane floci|aws`, default floci. The driver picks by whether
  it supplies an emulator endpoint; real-AWS verbs ride the stack's
  `<project>-<stack>-seeder` role (created on demand, MFA-gated, session
  cached). Read every plan before applying.
- **Secrets** live only in `envs/.env` files or the shell — never committed,
  never printed except as lengths and fingerprints in driver receipts.
- **Each root is a boundary.** Fix a thing inside its root (ledger, module,
  board, seeding declaration), not by reaching across roots or hand-creating
  matching resources on a plane.

## Infra — the shared fabrics (`iac/infra`)

Orbit supplies four ledger maps as Terraform variables; shape is validated
in `variables.tf`, credentials and placement live in `envs/.env`. Each map
is optional, but a run needs at least one non-empty; an empty ledger plans
no module (the `count` gate removes it entirely).

- **Queues** — FIFO, content-based deduplication off (producers send an
  explicit `MessageDeduplicationId`), 300 s visibility, 14-day retention.
  A `dlq` must name a queue in the same ledger and requires
  `max_receive_count` (1–1000); redrive targets are terminal — no DLQ
  chains, no self-redrive.
- **Cache** — one `aws_elasticache_serverless_cache` per entry. Redis only,
  lowercase DNS-style names, major version like `7`, storage 1–5000 GB,
  throughput 1000–15000000 ECPU/s, subnet/security-group IDs are plane
  values. TLS in transit is enforced by serverless; no AUTH token.
- **Atlas** — `M0` only, Atlas-style regions (`AP_SOUTHEAST_2`), one
  project-scoped SCRAM user, explicit IPv4/IPv6 CIDRs. No emulator exists:
  the driver sends an empty Atlas map on Floci, so local plans make no
  MongoDB Cloud calls and Atlas keys are not required there.
- **Aurora** — `aurora-postgresql` only, ACUs in 0.5 steps, encryption on by
  default; master credentials, subnet IDs are plane values.
- Every module emits a plan-time `fabric` output; the mocked tests assert
  it. Change `terraform/tests/<fabric>.tftest.hcl` alongside any shape
  change.

Ledgers, value keys, plane switch, failure modes:
[references/infra/values.md](references/infra/values.md) ·
[references/infra/fabrics.md](references/infra/fabrics.md) ·
[references/infra/operations.md](references/infra/operations.md)

### Docker twins — the short tour

| Twin | Host port | State | Stands in for |
|------|-----------|-------|---------------|
| `elasticmq/` | 9324 (UI 3001) | in memory | SQS queues + redrive |
| `mongo/` | 27017 | `mongo_data` volume | the document store |
| `redis/` | 6379 | none | the shared cache |
| `postgres/` | 5432 | `postgres_data` volume | Aurora Postgres |

Standalone, network-free compose stacks services can include in their own
files; the Terraform root never touches them. Known gaps: ElasticMQ keeps
content-based dedup on and sets no retention; local Redis has no AUTH or
encryption; there is no Atlas twin. Services reach destinations through
`QUEUE_URL`, `REDIS_ENDPOINT`, `MONGO_URI`, `DATABASE_URL`.

## Observability — New Relic as code (`iac/observability`)

Pure New Relic: no AWS provider in this root, and no edits reaching into
`iac/infra/terraform` or service code from here.

### How telemetry reaches New Relic

- **Push** — prod-stack services send OTLP traces + logs to the in-stack
  `otel-collector`, which forwards everything as OTLP/HTTP to
  `otlp.eu01.nr-data.net:443` with the ingest license key.
- **Scrape** — the same collector polls Prometheus endpoints: web
  `/api/metrics`, workers `:7001-7003`, postgres/redis/rabbitmq exporters.
- **Exception** — `document-parser` and `payment-webhook` ship all three
  signals directly to EU (both run where the collector cannot be reached).
- **Labels** — `deployment.environment` is `prod`/`floci` on the prod stack,
  `loadtest` on load rigs, `dev` for `ENV_TYPE=dev` stacks. Every NRQL query
  and every alert filters on it, so rig runs never page anyone.
- **Fail-open** — an empty `NEW_RELIC_LICENSE_KEY` makes the collector retry
  and drop; apps keep serving. Telemetry never fails a run.

Details and per-service endpoints:
[references/observability/telemetry-pipeline.md](references/observability/telemetry-pipeline.md)

### Add or change dashboards and alerts

1. Edit **both** templates of a board (`prod.tftpl` + `dev.tftpl`); the dev
   twin mirrors prod panel-for-panel and `make test` fails on drift. Every
   query filters `deployment.environment` plus `service.name`, and carries
   `"accountId": "${account_id}"`. Layout: tables full-width 12, charts pair
   at width 6, gauge rows four-up at width 3.
2. A new board wires a `modules/dashboard` call per board (tags via
   `scope`/`kind`/`env`), updates `tests/dashboards.tftest.hcl` counts and
   twin-parity lists, and adds a tour at `docs/services/<name>.md`.
3. An alert is a `modules/alert-condition` call in `alerts/<area>.tf`; the
   policy id comes from `newrelic_alert_policy.area["<area>"].id`. Windowing
   is shared (60 s, `event_flow`, 120 s delay) — vary only query and
   thresholds. Email routing needs no change unless adding a policy area.

Cookbooks: [references/observability/dashboards.md](references/observability/dashboards.md) ·
[references/observability/alerts.md](references/observability/alerts.md)

### Publish and state recovery

```sh
cd iac/observability
make env                          # envs/.env — put a real User NRAK- key in it
make fmt init validate test       # offline gate — exactly what CI runs
cd ../../tools/orbit
go run ./cmd/orbit check --plane floci        # resolves the NR account live
go run ./cmd/orbit plan --plane floci observability
go run ./cmd/orbit apply --plane floci --yes observability
```

`NEW_RELIC_API_KEY` must be a **User** key (`NRAK-...`); the ingest license
key is rejected, and `check` fails pre-plan on a key from the wrong account.
Floci forgets the state ledger on restart: `plan`/`apply` auto-restore the
latest local snapshot (expect *No changes*), falling back to
`orbit state restore`, then `orbit state recover` (generates imports from
the live plane and adopts it). **Never apply an "N to add" plan while boards are live**
— that duplicates the whole plane; the plan-guard exists to stop it.

Planes, recovery ladder, failure modes:
[references/observability/publishing.md](references/observability/publishing.md)

## Config — per-service config planes (`iac/config`)

One root, instantiated once per service stack in `orbit.yaml`. It seeds a
service's runtime configuration onto AWS:

- **Secret blob** — the `blob` map as one JSON version on Secrets Manager at
  `detectai/<service_slug>/secrets`.
- **SSM parameters** — every `ssm_parameters` entry as a plain `String`
  parameter under `/detectai/<service_slug>/<KEY>`.

The two planes are disjoint by design: a key lives in the blob or in SSM,
never both. Every name derives from `var.service_slug` (lowercase
digits/hyphens). Values are driver-supplied per stack from the service's own
`services/<service>/infra/environments/.env` — there is no values file in
`iac/config/`. `secret_recovery_window` is `0` on the emulator plane and
7–30 days on real AWS; a non-empty `emulator_endpoint` selects the emulator
plane. Because one root serves every service, a change here lands on all of
them — extra care, and the mocked `tests/plane.tftest.hcl` is the gate.

This skill owns **how seeding works**; each service skill owns its own keys,
length floors, and boot fail-fast semantics.

Mechanism, inputs, outputs: [references/config/seeding.md](references/config/seeding.md)

## Guardrails

- Never commit real `envs/.env` values — only `.env.example` enters git.
- Never hand-run terraform against a plane; the driver composes the backend.
- The ledger maps and the orbit declaration are the allowlists — fix a
  fabric by changing its map (or module), a board by changing its templates,
  a seeded key by changing its service's declaration. Never hand-create
  matching resources on a plane.
- Atlas is real MongoDB Cloud on the AWS plane only — review every plan.
- A widget is only as real as its telemetry: confirm the span/metric/log
  attribute actually flows before charting it.
- Never apply an "N to add" observability plan while boards are live —
  restore or import the ledger first; don't bypass the plan-guard.
- Do not cross service boundaries from here: shared fabrics end at the
  emitted endpoints, dashboards end at the NRQL contracts, config seeding
  ends at the seeded names.

## When you need depth

| Need | Go to |
|------|-------|
| Fabric resources and contracts | [references/infra/fabrics.md](references/infra/fabrics.md) |
| Ledgers, every value key, plane flick | [references/infra/values.md](references/infra/values.md) |
| Infra commands, failure modes, cleanup | [references/infra/operations.md](references/infra/operations.md) |
| Board JSON, widget/NRQL cookbook, twin parity | [references/observability/dashboards.md](references/observability/dashboards.md) |
| Policies, conditions, thresholds, notifications | [references/observability/alerts.md](references/observability/alerts.md) |
| Publish flow, state planes, recovery ladder | [references/observability/publishing.md](references/observability/publishing.md) |
| Push/scrape paths, labels, load-test telemetry | [references/observability/telemetry-pipeline.md](references/observability/telemetry-pipeline.md) |
| Blob vs SSM planes, inputs, outputs, offline gate | [references/config/seeding.md](references/config/seeding.md) |
| Infra docs (quickstart, concepts, reference) | `iac/infra/docs/README.md` |
| Observability docs, board tours, runbooks | `iac/observability/docs/README.md` |
| Config root overview | `iac/config/README.md` |
| The Orbit driver, carrier, sessions, state | `tools/orbit` (manifest: repo-root `orbit.yaml`) |
| Queue/cache contracts behind the ledgers | `services/payment-webhook/specification/messaging.md` · `services/chats/specification/references/cache.md` |
| A service's keys and boot semantics | that service's skill |

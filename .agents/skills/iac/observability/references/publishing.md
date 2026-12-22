# Publishing: env, gate, Orbit lane, recovery

Use this file to publish boards/alerts to New Relic. Driver mechanics (verbs, planes, state commands) live in the `orbit` skill; this file owns only the observability lane.

## Env file

`make env` copies `envs/.env.example` → `envs/.env` (gitignored, never overwrites).

| Key | Required | Default | Feeds |
|---|---|---|---|
| `NEW_RELIC_API_KEY` | yes | — | **User** API key (`NRAK-...`); the ingest license key is rejected |
| `NEW_RELIC_ACCOUNT_ID` | no | `123456` (mock) | target account |
| `NEW_RELIC_REGION` | no | `EU` | datacenter |
| `AWS_REGION` | no | `ap-southeast-2` | the **state bucket's** region, not New Relic's |

Precedence: a shell export of `NEW_RELIC_API_KEY` wins for one run; everything else is plain file content, shape-checked. The plane never comes from this file — it is selected per Orbit verb (`--plane aws` rides real AWS, floci is default). `var.newrelic_region` keeps `EU` and `var.environment` keeps `prod` in HCL; the latter is the label baked into prod-board NRQL, alert conditions, and notification names.

Schema injects these into the root (`TF_VAR_newrelic_api_key`, `TF_VAR_newrelic_account_id`, `TF_VAR_newrelic_region`).

## Flow

```sh
cd iac/observability
make env                          # once per machine; put a real User NRAK- key in envs/.env
make fmt init validate test       # offline gate — exactly what CI runs on PRs
```

Then, via the Orbit CLI (see `orbit` skill `cli.md`): `check` (validates `envs/.env`, resolves the account over GraphQL — fails pre-plan on a wrong-account or license-shaped key), `plan --plane <plane> observability`, review the plan, `apply --plane <plane> --yes observability`. The `observability` stack always requires `--yes`; the state bucket is created on demand on the first run. Nothing in CI publishes to New Relic — live applies are manual.

## State notes (observability specifics)

| | Floci (default) | Real AWS (`--plane aws`) |
|---|---|---|
| Bucket | `detectai-observability-tfstate-000000000000`, self-heals if missing | `detectai-observability-tfstate-<account>`, created versioned |
| State key | `observability/floci/terraform.tfstate` | `observability/terraform.tfstate` |
| Identity | emulator fake credentials | `detectai-observability-seeder` role, on demand, MFA-gated |

Floci needs `make floci-up` from the repo root. On Floci, a vanished ledger is auto-restored from the latest local snapshot before planning (expect *No changes*); a successful apply writes a fresh snapshot. On AWS, S3 versioning is authoritative — no automatic restore.

Recovery ladder (commands in the `orbit` skill `state.md`): auto-restore on `plan` → `state restore` → `state recover` (imports the 18 boards, 9 policies, 19 conditions, and notification resources; plan-guard verifies no duplication) → full teardown only for a duplicated account, per `docs/runbooks/recover-duplicate-dashboards.md`. Raw telemetry survives every path; board GUIDs, permalinks, alert IDs, and incident continuity do not.

## Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| `envs/.env is missing` | no `make env` yet | run it, fill the `NRAK-` key |
| key rejected as ingest-shaped | license key pasted | copy the User `NRAK-` key from NR *API keys* |
| wrong account resolved | key belongs to another NR account | `check` fails pre-plan — swap the key |
| `note: state ledger is empty after emulator restart; restoring …` | expected Floci restart | nothing — plan should say *No changes* |
| `warning: … empty and no local snapshot exists` | fresh machine / removed backups | `state restore --file …` or `state recover` |
| plan says "N to add" while boards are live | empty/partial ledger | stop before apply — restore or import; never bypass the plan-guard |
| apply refused without confirmation | observability always confirms | pass `--yes` once the plan is reviewed |

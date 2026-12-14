# Publishing to New Relic

## The env file

`make env` copies `envs/.env.example` → `envs/.env` (gitignored, never
overwrites). Keys:

| Key | Required | Default | Feeds |
|---|---|---|---|
| `NEW_RELIC_API_KEY` | yes | — | **User** API key (`NRAK-...`); the ingest license key is rejected |
| `NEW_RELIC_ACCOUNT_ID` | no | `123456` (mock) | target account |
| `NEW_RELIC_REGION` | no | `EU` | datacenter |
| `AWS_REGION` | no | `ap-southeast-2` | the **state bucket's** region, not New Relic's |

Precedence: a shell export of `NEW_RELIC_API_KEY` wins for one run —
everything else is plain file content, shape-checked.

The plane itself never comes from this file: `--plane aws` rides real AWS,
floci is the default, selected per Orbit verb.

`var.newrelic_region` keeps its `EU` default in the HCL and `var.environment`
keeps its `prod` default, which is the label baked into prod-board NRQL,
alert conditions and notification names.

## State planes

| | Floci (default) | Real AWS (`--plane aws`) |
|---|---|---|
| Bucket | `detectai-observability-tfstate-000000000000`, self-heals if missing | `detectai-observability-tfstate-<your account>`, created versioned |
| Apply | `--yes` required (observability always confirms) | `--yes` required |
| State key | `observability/floci/terraform.tfstate` | `observability/terraform.tfstate` |
| Run identity | the emulator's fake credentials | the `detectai-observability-seeder` role (created on demand, MFA-gated, cached) |

Floci needs `make floci-up` from the repo root; the real-plane MFA
device is derived from your IAM user, with no override.
`--plane floci|aws` (default floci) selects the plane on any Orbit verb.

## Command flow

From `observability`:

1. `make env` — once per machine.
2. `make fmt init validate test` — the offline gate; CI
   (`.github/workflows/observability.yaml`) runs exactly this on PRs to
   `main`/`staging` and pushes touching `observability/**`.
3. `go run ./cmd/orbit check --plane floci` (from `tools/orbit`) — Orbit validates
   `envs/.env`, previews the plane, and resolves the account name over GraphQL.
4. `go run ./cmd/orbit plan --plane floci observability && go run ./cmd/orbit apply --plane floci --yes observability`
   — the plane's state bucket is created on demand on the first run; on floci a
   vanished ledger is restored from the latest local snapshot before the plan,
   and a successful apply writes a fresh one.

## State snapshots and recovery

The bucket heals itself, but floci's **contents** do not. On the emulator,
`plan`/`apply` restore `latest.tfstate` before planning when the
ledger is gone (a `note:` line) and snapshot after a successful apply. On real
AWS nothing is automatic — S3 is versioned and durable, so local snapshots
would only risk rolling a newer authoritative ledger backwards.

| Command | Purpose |
|---------|---------|
| `orbit state status --plane <plane> observability` | ledger present? list the last ten snapshots |
| `orbit state backup --plane <plane> observability` | manual snapshot (apply already does this on floci) |
| `orbit state restore --plane <plane> --file <path> --force observability` | restore a snapshot; `--force` overwrites a non-empty ledger |
| `orbit state recover --plane <plane> --yes observability` | generate `imports.tf` from the live NR plane and apply it |

Snapshots live under `~/.local/share/orbit/detectai/state/observability/floci/`,
with slug/plane metadata validated on restore. The recovery ladder, in order:

1. **Automatic restore** — after a floci restart, just `orbit plan`; expect
   *No changes*.
2. **`orbit state restore`** — when a snapshot was copied from another machine
   and the ledger is empty.
3. **`orbit state recover`** — when no snapshot exists: import the 16 boards,
   8 policies, 16 conditions and the notification resources into state, with
   the plan-guard verifying no board would be duplicated.
4. **Full teardown** — only for an account that already holds two complete
   generations; see `docs/runbooks/recover-duplicate-dashboards.md`. The raw
   telemetry survives either path, but board GUIDs, permalinks, alert IDs and
   incident continuity do not.

## Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| `envs/.env is missing` | no `make env` yet | run it, fill the `NRAK-` key |
| key rejected as ingest-shaped | license key pasted instead of user key | copy the `NRAK-` key from NR *API keys* |
| wrong account resolved | key belongs to another NR account | `orbit check` fails pre-plan — swap the key |
| state bucket missing on real AWS | it self-heals; only a stale or wrong-region creds issue blocks it | rerun — the next plan/apply creates `detectai-observability-tfstate-<your account>` versioned on demand |
| `note: state ledger is empty after emulator restart; restoring …` | expected on floci after a container restart | nothing — the plan should say *No changes* |
| `warning: … empty and no local snapshot exists` | fresh machine or removed backup directory | check the plan; `orbit state restore --file …` or `orbit state recover` |
| `orbit plan` says "N to add" while boards are live | empty or partial state ledger | stop before apply — restore or import; never let the duplicate-guard plan through |
| apply refused without confirmation | the observability stack always requires it | pass `--yes` once the plan is reviewed |

## CI parity

The offline gate is the PR gate. Live applies are manual — nothing in CI
publishes to New Relic.

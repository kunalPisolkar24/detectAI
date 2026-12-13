# The config planes — Secrets Manager, SSM, and the Orbit carrier

The service keeps four credentials and ten plain settings. This page covers where each lives per plane, how the plane is provisioned and verified, and the carrier machinery (MFA, sessions) every verb rides. The driver behind it all is Orbit (`tools/orbit`, manifest in repo-root `orbit.yaml`) — here is what a service operator actually touches.

## Where each value lives

| Value | Dev plane | Prod plane | Load/e2e rig |
|-------|-----------|------------|--------------|
| `API_KEY` | process env, or `infra/environments/.env` (env wins) | Secrets Manager blob (`detectai/chats/secrets`) | `infra/environments/.env.load` (must match the service's value) |
| `MONGO_URI` | process env, or `infra/environments/.env` | Secrets Manager blob — same JSON object | `infra/environments/.env.load` |
| `REDIS_AUTH_TOKEN` | process env, or `infra/environments/.env` | Secrets Manager blob — same JSON object | `infra/environments/.env.load` |
| `NEW_RELIC_LICENSE_KEY` | process env, or `infra/environments/.env` | Secrets Manager blob — same JSON object | not needed unless telemetry is wired |

Plain settings — `PORT`, `DRAIN_TIMEOUT`, `MONGO_DATABASE`, `REDIS_ENDPOINT`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_TRACE_SAMPLE_RATIO`, `RATE_LIMIT_CREATE_MAX`, `RATE_LIMIT_WRITE_MAX` — come from process env over `infra/environments/.env` in dev, and from the SSM tree in prod.

Files that hold real values (`infra/environments/.env`, `infra/environments/.env.load`) are gitignored; only their committed templates ever enter the repository. The plane's *shape* — which keys are secret, which are plain config, the length floors — is the committed `chats-secrets` component in repo-root `orbit.yaml`. Setting `OTEL_EXPORTER_OTLP_ENDPOINT` additionally requires `NEW_RELIC_LICENSE_KEY` (≥ 16 chars); that dependency is declared as a `required_with` rule on the component.

## Two AWS sources, disjoint by contract

- **Secrets Manager** — one JSON blob, `detectai/chats/secrets`, whose keys are env names; the prod boot fetches it whole, once.
- **SSM parameters** — plain settings under `/detectai/chats/`, from the `ssm_parameters` keys on the `chats-secrets` component. `SecureString` parameters are refused.

A key seeded into **both** sources fails the boot loudly — the planes are disjoint by seeding contract, and the declaration refuses a key listed twice. A `.env` line outside the allowlists never reaches the plane: nothing is seeded implicitly.

## Fail-fast vs fail-closed

The split that matters at boot:

- **Fails the boot:** a missing or short credential, a malformed `MONGO_URI` / `REDIS_ENDPOINT`, a `PORT` outside 1–65535, a rate-limit max that is non-positive or non-integer, a sample ratio outside `(0, 1]`, and a set OTel endpoint without a ≥ 16-char license key.
- **Fails closed:** an unreadable `DRAIN_TIMEOUT`, database name, service name/version, or a missing rate-limit max — the safe default wins and the boot continues.
- **Degrades, never fails:** an unreachable Redis. `cache.Setup` installs `NullCache` + `NullLimiter` with a warning; Mongo and the RPCs are unaffected.

Changing any value means a restart — config is resolved once per boot.

## The verbs

Run from `tools/orbit`; every verb takes `--plane floci|aws` (default floci; auto-approved on the emulator plane, `--yes` required on real AWS) and targets the `chats-secrets` component (the `chats` stack resolves to it):

```sh
go run ./cmd/orbit check --plane floci                    # validate the values files, preview the plane — no terraform, no AWS
go run ./cmd/orbit plan --plane floci chats-secrets       # terraform plan against the selected plane
go run ./cmd/orbit apply --plane floci chats-secrets      # apply + verify — auto on floci, --yes on real AWS
go run ./cmd/orbit verify --plane floci chats-secrets     # read the live plane and match it against infra/environments/.env
```

`apply` verifies the seeded keys as part of the run, so onboarding a plane or seeding a values change end-to-end is one verb. The driver suite is `go test ./...` in `tools/orbit`.

`verify` reports **fingerprints and lengths only** (a 12-hex SHA-256 prefix per value) and exits 1 on drift. The state bucket and the seeder role are created on demand — nothing to bootstrap first.

## The carrier: MFA, sessions, and what bites

Every plane-writing verb — on **both** planes — rides `detectai-chats-seeder`, a least-privilege IAM role the engine converges on demand (a service never authors IAM). The rules an operator needs:

- **Sessions, cached.** On real AWS the assume asks for your MFA code and the resulting triplet is cached under `~/.local/share/orbit/detectai/sessions/` (owner-only). A still-valid cache hit skips the assume — so a `plan` → `apply` stretch prompts for the code **once**. Nothing is ever written to `~/.aws`; the triplet rides as env credentials and outranks any profile.
- **The session verbs:**

  | Verb | Acts on | What it does |
  |------|---------|--------------|
  | `orbit session clear --plane <plane> chats-secrets` | this service | delete the cached triplet; the next verb assumes again |
  | `orbit session refresh --plane <plane> chats-secrets` | this service | re-mint the triplet (MFA prompt if needed) |
- **Teardown of the role itself runs on your personal credentials** — a role cannot assume itself — as does the trust resolution. An assumed-role caller cannot derive an MFA device: ride your IAM user credentials instead.

## Teardown verbs

| Verb | Removes | Keeps |
|------|---------|-------|
| `orbit destroy --yes chats-secrets` | the secret + versions, the SSM parameters (terraform destroy) | state bucket, ledger, seeder role |
| `orbit destroy --yes --purge-state chats-secrets` | everything above, plus every object version and the state bucket (add `--drop-seeder` for the role) | nothing |
| `orbit drop-seeder --yes chats-secrets` | the seeder policy and role only (personal creds) | state bucket, ledger, stack resources |

Destroy always needs `--yes`. Destroy schedules the secret into its recovery window (30 days on real AWS; the emulator always uses 0). Skipping an existing window needs `--force-delete` on the destroy call.

## Rotation

1. Update the value in the plane it lives in (`orbit apply` for prod; edit the file for dev).
2. Restart the service. Config is resolved **once** per boot, so a rotated key goes live exactly when a new instance starts — never mid-flight.

## Gotchas

- The state ledger is derived per (service, account) with separate keys per plane — a change of region or account points terraform at a different, empty ledger; `plan` offers to recreate everything, and nothing migrates.
- The emulator's S3 and Secrets data is in-memory: a container restart can drop it. Any terraform verb recreates the bucket, so a bare `orbit apply` rebuilds the plane (Orbit snapshots ledgers under `~/.local/share/orbit/detectai/state/` and restores them on the emulator plane).
- Real AWS needs Terraform ≥ 1.10 for the `use_lockfile` backend flag.
- The state file stores `secret_string` in plaintext — keep the prod bucket versioned, encrypted, and access-restricted.
- The emulator accepts every IAM call but never enforces IAM policies — a green apply there proves structure only; enforcement bites on real AWS.

## Hygiene checklist

- [ ] Real values only in gitignored files — never in templates, no matter how harmless they look.
- [ ] `API_KEY` ≥ 16 chars, and `MONGO_URI` / `REDIS_ENDPOINT` well-formed (the boot enforces all three).
- [ ] `REDIS_AUTH_TOKEN` ≥ 16 chars whenever `REDIS_ENDPOINT` is `rediss://`.
- [ ] Nothing echoes a credential into logs — the service never does; keep your own tooling equally quiet.
- [ ] Do not add a second credential carrier — one api key, plus the asserted user header it authenticates.
- [ ] Rotate with only the documented apply + restart flow, so every component reads the same version.

The driver behind every verb above is Orbit in `tools/orbit` (manifest schema, terraform lifecycle); this service's runtime view of the credential is `docs/guides/secrets.md`.

[Back to the briefing](../SKILL.md)

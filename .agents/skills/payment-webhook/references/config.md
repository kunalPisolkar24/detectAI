# The config planes — Secrets Manager, SSM, and the Orbit carrier

The service keeps secrets deliberately small: **one credential guards every
webhook** — `PADDLE_WEBHOOK_SECRET` — plus the observability license key when
telemetry is on. This page covers where each value lives per plane, how the
plane is provisioned and verified, and the carrier machinery (MFA, sessions)
every verb rides. The driver behind it all is Orbit (`tools/orbit`, manifest in
repo-root `orbit.yaml`) — here is what a service operator actually touches.

## Where each value lives

| Value | Dev plane | Prod plane | Load/e2e rig |
|-------|-----------|------------|--------------|
| `PADDLE_WEBHOOK_SECRET` | process env, or `infra/environments/.env` (env wins) | Secrets Manager blob (`detectai/payment-webhook/secrets`) | `infra/environments/.env.load` (must match the service's value) |
| `NEW_RELIC_LICENSE_KEY` | process env, or `infra/environments/.env` | Secrets Manager blob — same JSON object | not needed |

Files that hold real values (`infra/environments/.env`, `infra/environments/.env.load`) are gitignored;
only their committed templates (`.env.example`, `.env.load.example`) ever
enter the repository. The plane's *shape* — which keys are secret, which are
plain config, the length floors — is the committed `payment-webhook-secrets`
component in repo-root `orbit.yaml`; the values stay out of git entirely.

## Two AWS sources, disjoint by contract

- **Secrets Manager** — one JSON blob, `detectai/payment-webhook/secrets`,
  whose keys are env names; the prod boot fetches it whole, once.
- **SSM parameters** — plain, non-secret settings under
  `/detectai/payment-webhook/`, from the `ssm_parameters` keys on the
  `payment-webhook-secrets` component
  (`PORT`, `DRAIN_TIMEOUT`, `MAX_BODY_BYTES`, `QUEUE_URL`, `PUBLISH_BUDGET`).

A key seeded into **both** sources fails the boot loudly — the planes are
disjoint by seeding contract, and the declaration refuses a key listed twice.
A `.env` line outside the allowlists never reaches the plane: nothing is
seeded implicitly.

## The verbs

Run from `tools/orbit`; every verb takes `--plane floci|aws`
(default floci; auto-approved on the emulator plane, `--yes` on
real AWS) and targets the `payment-webhook-secrets` component:

```sh
go run ./cmd/orbit check --plane floci                            # validate the values files, preview the plane — no terraform, no AWS
go run ./cmd/orbit plan --plane floci payment-webhook-secrets     # terraform plan against the selected plane
go run ./cmd/orbit apply --plane floci payment-webhook-secrets    # apply + verify — auto on floci, --yes on real AWS
go run ./cmd/orbit verify --plane floci payment-webhook-secrets   # read the live plane and match it against infra/environments/.env
```

`apply` verifies the seeded keys as part of the run — onboarding a plane or
seeding a values change end-to-end is that one verb. The driver suite is
`go test ./...` in `tools/orbit`.

Supporting verbs: `verify` reports **fingerprints and lengths only**
(first 12 hex of a SHA-256 per value) and exits 1 on drift; the teardown and
session verbs are in the tables below. The state bucket and the seeder role
are created on demand — nothing to bootstrap first.

## The carrier: MFA, sessions, and what bites

Every plane-writing verb — on **both** planes — rides
`detectai-payment-webhook-seeder`, a least-privilege IAM role the engine
converges on demand (a service never authors IAM). The rules an operator
needs:

- **Sessions, cached.** On real AWS the assume asks for your MFA code
  and the resulting triplet is cached under
  `~/.local/share/orbit/detectai/sessions/` (owner-only). A still-valid cache
  hit skips the assume — so a `plan` → `apply` stretch prompts for the code
  **once**. Nothing is ever written to `~/.aws`; the triplet rides as env
  credentials and outranks any profile.
- **The session verbs:**

  | Verb | Acts on | What it does |
  |------|---------|--------------|
  | `orbit session clear --plane <plane> payment-webhook-secrets` | this service | delete the cached triplet; the next verb assumes again |
  | `orbit session refresh --plane <plane> payment-webhook-secrets` | this service | re-mint the triplet (MFA prompt if needed) |
- **Teardown of the role itself runs on your personal credentials** — a role
  cannot assume itself — as does the trust resolution. An assumed-role caller
  cannot derive an MFA device: ride your IAM user credentials instead.

## Teardown verbs

| Verb | Removes | Keeps |
|------|---------|-------|
| `orbit destroy --yes payment-webhook-secrets` | the secret + versions, the SSM parameters (terraform destroy) | state bucket, ledger, seeder role |
| `orbit destroy --yes --purge-state payment-webhook-secrets` | everything above, plus every object version and the state bucket (add `--drop-seeder` for the role) | nothing |
| `orbit drop-seeder --yes payment-webhook-secrets` | the seeder policy and role only (personal creds) | state bucket, ledger, stack resources |

Destroy always needs `--yes`. Destroy schedules the secret into its recovery window
(30 days on real AWS; the emulator always uses 0). Skipping an existing
window needs `--force-delete` on the destroy call.

## Rotation

1. Update the value in the plane it lives in (`orbit apply` for prod;
   edit the file for dev).
2. Restart the service. Config is resolved **once** per boot, so a rotated
   key goes live exactly when a new instance starts — never mid-flight.

For a real rotation, Paddle's dashboard and this secret must change together:
the dashboard pairs its destination with one signing secret at a time.

## Gotchas

- The state ledger is derived per (service, account) with separate keys per
  plane — a change of region or account points terraform at a different,
  empty ledger; `plan` offers to recreate everything, and nothing migrates.
- The emulator's S3 and Secrets data is in-memory: a container restart can
  drop it. Any terraform verb recreates the bucket, so a bare
  `orbit apply` rebuilds the plane (Orbit snapshots ledgers under
  `~/.local/share/orbit/detectai/state/` and restores them on the emulator plane).
- Real AWS needs Terraform ≥ 1.10 for the `use_lockfile` backend flag.
- The state file stores `secret_string` in plaintext — keep the prod bucket
  versioned, encrypted, and access-restricted.
- The emulator accepts every IAM call but never enforces IAM policies — a
  green apply there proves structure only; enforcement bites on real AWS.

## Hygiene checklist

- [ ] Real values only in gitignored files — never in templates, no matter
      how harmless they look.
- [ ] `PADDLE_WEBHOOK_SECRET` is ≥ 16 characters (the boot enforces it; make
      it long anyway).
- [ ] Nothing echoes the credential into logs — the service never does; keep
      your own tooling equally quiet.
- [ ] Do not add a second webhook credential ("the same key in an `x-api-key`
      header too") — one secret, one header.
- [ ] Rotate with only the documented apply + restart flow, so every
      component reads the same version.

The driver behind every verb above is Orbit in `tools/orbit` (manifest schema,
the terraform lifecycle); this service's runtime view of the
credential is `docs/guides/secrets.md`.

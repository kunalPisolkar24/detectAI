# The config planes — Secrets Manager, SSM, and the Orbit carrier

What Orbit runs for this service, what the planes are, and the gotchas that bite.
The driver behind every verb is Orbit (`tools/orbit`, manifest in repo-root
`orbit.yaml`, stack in `iac/config/terraform`) — here is what a service
operator actually touches.

## What the stack creates (two resources, one naming root)

| Resource | Name | Who reads it |
|----------|------|--------------|
| Secrets Manager blob | `detectai/document-parser/secrets` | prod config plane at boot — one fetch, JSON of env-named keys |
| SSM parameters | `/detectai/document-parser/<KEY>` | prod config plane at boot — non-secret config from the `ssm_parameters` keys on the `document-parser-secrets` component in `orbit.yaml` |

The stack never deploys the app and creates no IAM — its job is data, not
permissions; the app reads the blob and the prefix under whatever identity
its environment carries. The seeder role
(`detectai-document-parser-seeder`, policy `service_secrets` in `orbit.yaml`) is out-of-stack
by design (terraform never manages its own carrier):

- Trust: the **auto-detected ambient caller**; an assumed-role caller strips to
  its base role, and with no derivable device the verb refuses — ride your IAM
  user instead.
- Carrier verbs assume the role with your MFA; the triplet rides as env
  credentials — outranks any profile, nothing written to `~/.aws` — and is
  cached under `~/.local/share/orbit/detectai/sessions/` so a plan → apply
  stretch prompts once. Before every session resolve the role is created when
  missing and reconciled (trust, session cap, `service_secrets` policy); a
  converged role passes silently, and a cached session only skips the assume
  and its MFA prompt.
- `orbit session clear --plane <plane> document-parser-secrets` drops the
  cached session; `orbit session refresh …` re-mints it.
- The role teardown runs on personal creds (a role cannot delete itself).

## Two planes, flipped by one flag

`orbit <verb> --plane floci|aws` selects everything: `floci` → the
Floci/LocalStack emulator (dummy `test` credentials, auto-approved apply,
in-memory state, 0-day secret deletion); `aws` → real AWS (ambient personal
creds + the MFA-gated seeder session, `--yes` required, 30-day recovery
window). Every AWS name derives from the declaration's slug — the state
bucket `detectai-document-parser-tfstate-<account>` is created on demand; the
two planes hold separate state keys (`document-parser/floci/…` vs
`document-parser/…`). The provider block adapts itself; nothing in the stack
reads an account id. The app runtime carries no endpoint knob — its
credentials ride boto3's default chain from the deployment environment.

The emulator accepts every IAM call but never enforces IAM policies — a
green apply there proves structure only; enforcement bites on real AWS.

## The verb order

```sh
make env                       # infra/environments/.env — the single config input
cd tools/orbit
go run ./cmd/orbit check --plane floci                          # validate + preview plane/vars — no terraform, no AWS
go run ./cmd/orbit plan --plane floci document-parser-secrets   # bucket and seeder role ride on demand
go run ./cmd/orbit apply --plane floci document-parser-secrets  # apply + verify (auto on the emulator, --yes on real AWS)
go run ./cmd/orbit verify --plane floci document-parser-secrets # live plane vs .env — fingerprints only, exit 1 on drift
```

`apply` verifies the seeded keys as part of the run — onboarding a plane or
seeding a values change end-to-end is that one verb.

Orbit is the only bridge into terraform: it parses and validates
`infra/environments/.env` against the `document-parser-secrets` component, composes the backend
config into a temp file, and feeds `init -reconfigure` — terraform never
reads `.env`, and **bare `terraform init` is never valid** in
`iac/config/terraform`. Validation repeats at three layers by
design (Orbit rules → stack `variables.tf` → manifest schema).

## Teardown verbs

| Verb | Removes | Keeps |
|------|---------|-------|
| `orbit destroy --yes document-parser-secrets` | blob + SSM parameters | state bucket, ledger, seeder role |
| `orbit destroy --yes --purge-state document-parser-secrets` | all of it, plus object versions and the bucket (add `--drop-seeder` for the role) | nothing |
| `orbit drop-seeder --yes document-parser-secrets` | the seeder policy + role only (personal creds; the role cannot delete itself) | state bucket, ledger, stack resources |

`terraform destroy` never touches the state bucket — only a purge-state
destroy does, and only after destroy succeeded. Destroy always needs `--yes`.
Destroy schedules the secret into the
recovery window (30 days, or whatever `recovery_window` the declaration
seeded); the emulator plane always uses 0.

## Gotchas

- A change of region or account points terraform at a different, empty
  ledger — `plan` offers to recreate everything; nothing migrates.
- The emulator's S3/Secrets data is in-memory: a container restart can drop
  it. Any terraform verb recreates the bucket, so a bare
  `orbit apply` rebuilds the plane (Orbit snapshots ledgers under
  `~/.local/share/orbit/detectai/state/` and restores them on the emulator plane).
- Real AWS needs Terraform ≥ 1.10 for the `use_lockfile` backend flag.
- The state file stores `secret_string` in plaintext — keep the prod bucket
  versioned, encrypted, access-restricted.
- Skipping an existing recovery window needs `--force-delete` on the destroy call.

Full operator guide: `services/document-parser/docs/guides/infrastructure.md`
· credential handling: `services/document-parser/docs/guides/secrets.md`
· the driver's own mechanics: `tools/orbit` + repo-root `orbit.yaml`.

[Back to the briefing](../SKILL.md)

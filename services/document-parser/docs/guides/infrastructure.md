# Infrastructure

Provisioning for what the app reads at boot: one Secrets Manager blob + SSM parameters. No IAM resources, no app deployment. Driver: Orbit (`tools/orbit/`, component `document-parser-secrets` in repo-root `orbit.yaml`) against the shared stack `iac/config/terraform/`. Runtime handling of the key: [Secrets](secrets.md).

## What the stack creates

| Resource | Name | Read by |
|----------|------|---------|
| Secrets Manager blob | `detectai/document-parser/secrets` | prod plane at boot: one fetch, JSON object with env-named keys (`API_KEY`, `NEW_RELIC_LICENSE_KEY`) |
| SSM parameters | `/detectai/document-parser/<KEY>` | prod plane at boot: non-secret config, seeded from the `ssm_parameters` keys on the component in `orbit.yaml` |

The blob is read whole, so adding a key is terraform-only. No S3 state bucket in the stack and no IAM — the app reads under its environment's identity; the stack manages data, not permissions.

```mermaid
graph LR
    START(["start: prod boot"]) --> APP["the app<br/>prod config plane"]
    APP --> SEC["one Secrets Manager get<br/>the whole JSON blob"]
    APP --> SSM["one SSM prefix read<br/>/detectai/document-parser/*"]
    SEC --> LOCK["config plane builds Settings"]
    SSM --> LOCK
    LOCK --> END(["end: service ready"])
```

### Seeder identity

Role `detectai-document-parser-seeder`, created on demand by carrier verbs (out-of-stack):

- `service_secrets` policy (`orbit.yaml`): state-bucket lifecycle, secret + SSM write/read.
- Trust: your ambient caller, auto-detected (`aws sts get-caller-identity` under personal credentials; an assumed-role session reduces to its base role and cannot derive an MFA device — the verb dies asking for IAM-user credentials).
- Carrier verbs assume it with your MFA code for a 12-hour session and inject the temporary credential triplet as env vars (outranks local profiles; nothing written to `~/.aws`). Cached under `~/.local/share/orbit/detectai/sessions/`; from `tools/orbit/`, `go run ./cmd/orbit session clear|refresh --plane <plane> document-parser-secrets` drops/re-mints it, so plan → apply prompts once.
- Before every session resolve, the role is created if missing and reconciled (trust re-anchored, 12 h cap, policy re-attached on drift). A converged role passes silently.
- Teardown of the role (`--drop-seeder`) runs on personal credentials — a role cannot assume itself.

## Two planes

Selected by `--plane`: `floci` (default, emulator) or `aws` (real).

```mermaid
graph LR
    START(["start: orbit apply"]) --> FLAG{"the plane flag<br/>(--plane)"}
    FLAG -->|"floci (default)"| EMU["emulator plane (Floci/LocalStack)<br/>dummy test credentials<br/>auto-approved apply"]
    FLAG -->|"aws"| REAL["real AWS plane<br/>your real credentials<br/>--yes required"]
    EMU --> END(["end: stack applied"])
    REAL --> END
```

| | Emulator | Real AWS |
|--|----------|----------|
| Credentials | dummy `test`/`test`, profile stripped | ambient personal creds via MFA-gated seeder session |
| State bucket | `detectai-document-parser-tfstate-000000000000` (created on demand) | `detectai-document-parser-tfstate-<account>` |
| Secret recovery window | 0 days (instant delete) | 30 days (`SECRET_RECOVERY_WINDOW`: 0 or 7–30) |
| Apply | auto-approved | requires `--yes` |

`providers.tf` adapts: emulator gets test credentials, `skip_*` flags, and endpoint overrides (`secretsmanager`, `ssm`, `iam`, `sts`); real AWS leaves them unset. Names are pinned (`detectai/...`); nothing reads an account id. Caveat: the emulator accepts IAM calls but never enforces policies — a green apply proves structure only.

## Pipeline

`infra/environments/.env` → Orbit (parse → validate → `TF_VAR_*`) → terraform → plane. Terraform never reads `.env`. Orbit prints secrets only as lengths/fingerprints.

```mermaid
graph LR
    START(["start"]) --> ENV["infra/environments/.env<br/>(make env from .env.example)"]
    ENV --> VAL{"Orbit<br/>parse + validate"}
    VAL -->|"invalid"| FAIL["named config error<br/>terraform never touched"] --> END(["end"])
    VAL -->|"valid"| TF["backend config composed per plane<br/>init -reconfigure · plan · apply"]
    TF --> LIVE["secret blob + SSM parameters<br/>in the selected plane"]
    LIVE --> END
```

Validation is layered on purpose: Orbit checks input (component length/`required_with` rules in `orbit.yaml`), `iac/config/terraform/variables.tf` guards the stack, and the manifest schema guards the declaration. No `backend.*.hcl` files exist — Orbit composes backend config into a temp file for `init -reconfigure`. Never run bare `terraform init` in `iac/config/terraform`.

## First-time setup

From repo-root `tools/orbit/`:

```sh
cd tools/orbit   # from repo root; the .env lives at services/document-parser/infra/environments/.env
go run ./cmd/orbit check --plane floci                          # validate .env, preview — no terraform, no AWS
go run ./cmd/orbit plan --plane floci document-parser-secrets   # plan against the selected plane
go run ./cmd/orbit apply --plane floci document-parser-secrets  # apply + verify (auto on emulator, --yes on real AWS)
```

Create the env file first, from `services/document-parser/`: `make env`, then set a real `API_KEY`.

No bootstrap step: the first carrier verb creates the state bucket (`detectai-document-parser-tfstate-<account>`) and the seeder role when missing, then assumes the role (MFA prompt + 12 h cached session on real AWS; prompt-free on the emulator).

## Verify after apply

```sh
go run ./cmd/orbit verify --plane floci document-parser-secrets
```

Reads the live plane (SSM prefix, paginated; secret status + blob) and matches it against `infra/environments/.env`. No values print — rows carry lengths and short SHA-256 fingerprints:

```text
ssm /detectai/document-parser/MAX_PDF_PAGES fp 3f2b9a1d8c4e
...
secret API_KEY fp 9d8f3c1a2b4e
verify: seeded plane matches values (14 keys matched)
```

Unseeded extras are listed as notes; missing or fingerprint-different expected keys fail the run. Real AWS rides the same seeder session.

## Teardown

Run from `tools/orbit/`:

| Command | Removes | Keeps |
|---------|---------|-------|
| `orbit destroy --yes document-parser-secrets` | secret + versions, SSM parameters | state bucket, ledger, seeder role |
| `orbit destroy --yes --purge-state document-parser-secrets` | above, plus every object version and the state bucket | nothing (add `--drop-seeder` for the role) |
| `orbit drop-seeder --yes document-parser-secrets` | seeder policy and role (personal credentials) | state bucket, ledger, stack resources |

- `terraform destroy` never touches the state bucket; only `--purge-state` deletes it, after destroy succeeds.
- Destroy schedules the secret into its recovery window (30 days, or `SECRET_RECOVERY_WINDOW`; 0 on the emulator = no window). Skipping an existing window needs `--force-delete`.
- After a plain destroy, `orbit apply` reuses the kept (now empty) ledger.

## Good to know

- State keys are per (service, account, plane): `document-parser/floci/…` vs `document-parser/…`. Changing region/account points at a different, empty ledger — `plan` offers to recreate everything; nothing migrates.
- Emulator S3/Secrets data is in-memory and can vanish on container restart. Any terraform verb recreates the bucket, so a bare `orbit apply` rebuilds the plane (Orbit also snapshots ledgers under `~/.local/share/orbit/detectai/state/` and restores them on the emulator).
- Real AWS needs Terraform ≥ 1.10 (`use_lockfile` backend flag).
- Terraform state stores `secret_string` in plaintext — keep the prod bucket versioned, encrypted, access-restricted.
- Full CLI: `go run ./cmd/orbit --help` from `tools/orbit` (`plan`/`apply`/`verify`/`destroy`/`state`/`session`/`drop-seeder`), used directly — no make wrapper.

## Testing the stack

- `terraform test` in `iac/config/terraform/` (mocked AWS provider): slug drives the secret name and `/detectai/<slug>/` SSM prefix; seeded parameters land on the service prefix; unset SSM map seeds nothing.
- `go test ./...` in `tools/orbit`: driver suite, incl. manifest integration tests pinning stacks to `iac/`.

Next: [Secrets](secrets.md) · [Make Commands](../reference/make.md) · [iac/config README](../../../../iac/config/README.md).

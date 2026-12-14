# Infrastructure

How this service's app-side AWS slice gets provisioned: the credential store and the non-secret config parameters — and no IAM of any kind. Driven by Orbit from `tools/orbit` against the one shared terraform stack in `iac/config/terraform/`; the declaration is the `document-parser-secrets` component in repo-root `orbit.yaml`. Read the [secrets guide](secrets.md) first if you are here for how the key is handled at runtime — this page is about provisioning it. The stack does not deploy the app: terraform manages only what the app *reads*.

## What the stack creates

| Resource | Name | Who reads it, when |
|----------|------|--------------------|
| Secrets Manager blob | `detectai/document-parser/secrets` | the prod config plane at boot — one fetch of a JSON blob whose keys are env names (`API_KEY`, license key) |
| SSM parameters | `/detectai/document-parser/<KEY>` | the prod config plane at boot — non-secret runtime config, seeded from the `.env` allowlist (the `ssm_parameters` keys on the `document-parser-secrets` component in `orbit.yaml`) |

Because the blob is read whole at boot, adding a key later is a terraform-only change — no consumer-side schema migration. No S3 in the stack (the app is stateless, so the state bucket is deploy-tooling territory, not a stack resource) and no IAM: the app reads the blob and the prefix under whatever identity its environment carries — the stack's job is data, not permissions.

```mermaid
graph LR
    START(["start: prod boot"]) --> APP["the app<br/>prod config plane"]
    APP --> SEC["one Secrets Manager get<br/>the whole JSON blob"]
    APP --> SSM["one SSM prefix read<br/>/detectai/document-parser/*"]
    SEC --> LOCK["config plane builds Settings"]
    SSM --> LOCK
    LOCK --> END(["end: service ready"])
```

### The seeder identity

| Role | Created by | Can do |
|------|------------|--------|
| `detectai-document-parser-seeder` (seeder, out-of-stack) | any carrier verb, on demand | the single carrier for this service's AWS writes — state-bucket lifecycle, secret and SSM write/read (the `service_secrets` policy in `orbit.yaml`), trusting your identity with MFA |

- Trust: **your ambient caller, auto-detected** (`aws sts get-caller-identity` under personal credentials — an assumed-role session strips down to its base role).
- Carrier verbs assume the seeder role with your MFA code for a **12-hour session** — the STS role-session ceiling — and inject that temporary triplet as env credentials: they outrank any local profile, so nothing is written to `~/.aws`.
- The triplet is cached under `~/.local/share/orbit/detectai/sessions/` (`go run ./cmd/orbit session clear --plane <plane> document-parser-secrets` drops the cached session; `session refresh` re-mints it), so a plan → apply stretch prompts for the code once.
- An assumed-role caller cannot derive an MFA device — the verb dies and asks you to ride your IAM user credentials instead.
- Before every session resolve — cached or fresh — the role is created when missing — true right after a full wipe, or whenever the emulator restart lost it — and an existing one is reconciled: trust re-anchored to the caller, 12-hour cap raised, `seeder-policy` re-attached on drift. Convergence is what keeps a policy change from outliving a still-valid cached triplet; a converged role passes silently, and a cached session only skips the assume and its MFA prompt.
- The role teardown (`--drop-seeder`) is the one step outside the carrier session: a role cannot assume itself, so it runs on your personal credentials.

## Two planes

One stack, two destinations, flipped by the verb's plane flag (`--plane floci`, the default, or `--plane aws`):

```mermaid
graph LR
    START(["start: orbit apply"]) --> FLAG{"the plane flag<br/>(--plane)"}
    FLAG -->|"floci (default)"| EMU["emulator plane (Floci/LocalStack)<br/>dummy test credentials<br/>auto-approved apply"]
    FLAG -->|"aws"| REAL["real AWS plane<br/>your real credentials<br/>--yes required"]
    EMU --> END(["end: stack applied"])
    REAL --> END
```

| | Emulator (Floci/LocalStack) | Real AWS |
|--|-----------------------------|----------|
| Selected by | the default plane (`--plane floci`) | the explicit `--plane aws` flag |
| Credentials | dummy `test`/`test`, any profile stripped | ambient personal creds; verbs ride an MFA-gated seeder role session (env triplet) |
| State bucket | `detectai-document-parser-tfstate-000000000000` (derived; created on demand) | `detectai-document-parser-tfstate-<your account>` (derived) |
| Secret deletion | instant (0-day recovery window) | 30-day recovery window (`SECRET_RECOVERY_WINDOW` seeds 0 or 7–30 instead) |
| Apply | auto-approved | needs `--yes` |

The provider block adapts itself (`providers.tf`): the emulator plane gets `test` credentials, `skip_*` flags, and endpoint overrides for `secretsmanager`, `ssm`, `iam`, `sts`; the real-AWS plane leaves all of that unset. The stack itself is addressed entirely by service-pinned names (`detectai/...`) — nothing in it reads an account id. One caveat: the emulator accepts every IAM call but **never enforces IAM policies** — a green apply there proves structure only; enforcement bites on real AWS.

## The provisioning pipeline

`infra/environments/.env` → Orbit (parse → validate → `TF_VAR_*`) → terraform → the selected plane. Terraform never reads `.env`; Orbit is the only bridge, and it prints secrets only as lengths and fingerprints, never values.

```mermaid
graph LR
    START(["start"]) --> ENV["infra/environments/.env<br/>(make env from .env.example)"]
    ENV --> VAL{"Orbit<br/>parse + validate"}
    VAL -->|"invalid"| FAIL["named config error<br/>terraform never touched"] --> END(["end"])
    VAL -->|"valid"| TF["backend config composed per plane<br/>init -reconfigure · plan · apply"]
    TF --> LIVE["secret blob + SSM parameters<br/>in the selected plane"]
    LIVE --> END
```

Validation repeats at three layers on purpose (defense-in-depth, not duplication): Orbit checks human input (including the component's length/`required_with` rules) before terraform runs, `iac/config/terraform/variables.tf` protects the stack, and the manifest schema in `orbit.yaml` protects the declaration contract for any caller. There are no `backend.*.hcl` files — Orbit composes the backend config (bucket, key, region, per-plane flags) into a temp file and feeds `init -reconfigure`; bare `terraform init` is never valid in `iac/config/terraform`.

## First-time setup

From the service root (`services/document-parser`):

```sh
make env                        # create infra/environments/.env from the example; set a real API_KEY
cd tools/orbit
go run ./cmd/orbit check --plane floci                          # validate .env, preview plane and vars (no terraform, no AWS)
go run ./cmd/orbit plan --plane floci document-parser-secrets   # plan against the selected plane
go run ./cmd/orbit apply --plane floci document-parser-secrets  # apply + verify (auto on the emulator; --yes on real AWS)
```

No bootstrap step: the first carrier verb creates the state bucket
(`detectai-document-parser-tfstate-<account>`) and the seeder role when they are
missing, then assumes the role. On real AWS that first assume asks for your MFA
code and caches the 12-hour session; on the emulator it is prompt-free. One
versioned bucket per (service, account) keeps parallel testing from colliding
on one ledger.

## Verifying after apply

`go run ./cmd/orbit verify --plane floci document-parser-secrets` reads the live plane directly — SSM parameters under the prefix (paginated), plus the secret's status and stored blob — and matches them against what `infra/environments/.env` would seed: reality, not terraform's ledger. No value ever prints; rows carry lengths and short SHA-256 fingerprints only, and a fingerprint equal to the one computed from `.env` proves the stored value is the one you configured.

```text
ssm /detectai/document-parser/MAX_PDF_PAGES fp 3f2b9a1d8c4e
...
secret API_KEY fp 9d8f3c1a2b4e
verify: seeded plane matches values (14 keys matched)
```

Anything on the plane that `.env` does not seed is flagged and listed as a note; anything expected but missing or fingerprint-different fails the run. On real AWS it rides the same MFA-gated seeder session as the other carrier verbs.

## Teardown

| Command | Removes | Keeps |
|---------|---------|-------|
| `orbit destroy --yes document-parser-secrets` | the secret + versions, the SSM parameters (terraform destroy) | state bucket, ledger, seeder role |
| `orbit destroy --yes --purge-state document-parser-secrets` | everything above, **plus** every object version and the state bucket itself | nothing (add `--drop-seeder` for the role) |
| `orbit drop-seeder --yes document-parser-secrets` | the seeder policy and role only (your personal credentials — the role cannot delete itself) | state bucket, ledger, stack resources |

- `terraform destroy` never touches the state bucket — only a purge-state destroy deletes it, and only after destroy succeeded.
- Destroy schedules the secret into the recovery window (30 days, or whatever `SECRET_RECOVERY_WINDOW` seeded); `0` on the emulator means no window at all. Skipping an existing window needs `--force-delete`: `go run ./cmd/orbit destroy --plane <plane> --yes --force-delete document-parser-secrets` from `tools/orbit`.
- After a plain destroy, re-applying is just `orbit apply` — init reuses the kept ledger, which now holds empty state.

## Good to know

- The state ledger is derived per (service, account), and the two planes hold separate state keys (`document-parser/floci/…` vs `document-parser/…`) — a change of region or account points terraform at a different, empty ledger; `plan` offers to recreate everything, and nothing migrates.
- The emulator's S3 and Secrets data is in-memory: a container restart can drop it. Any terraform verb recreates the bucket, so a bare `orbit apply` rebuilds the whole plane (Orbit also snapshots ledgers locally under `~/.local/share/orbit/detectai/state/` and restores them on the emulator plane).
- Real AWS needs Terraform ≥ 1.10 for the `use_lockfile` backend flag.
- The state file stores `secret_string` in plaintext — keep the prod bucket versioned, encrypted, and access-restricted.
- The full command surface is Orbit's CLI (`plan`/`apply`/`verify`/`destroy`/`state`/`session`/`drop-seeder`); `go run ./cmd/orbit --help` from `tools/orbit` prints it.

## Testing

- `terraform test` (from `iac/config/terraform/`, mocked AWS provider, no emulator or real AWS) asserts the slug drives every name at the stack level: the secret contract name and the `/detectai/<slug>/` SSM prefix are outputs of the slug, seeded parameters land on the service prefix, and an unset SSM map seeds nothing.
- `go test ./...` in `tools/orbit` — the Orbit driver suite, including the repository-manifest integration tests that pin these stacks to `iac/`.

## Next Steps

- **[Secrets](secrets.md)** — where the credential lives per plane and how the runtime resolves it
- **[Make Commands](../reference/make.md)** — every make target, annotated
- **[iac/config README](../../../iac/config/README.md)** — the shared config stack behind all of this

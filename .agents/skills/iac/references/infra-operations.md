# Operations — verify, troubleshoot

Everything runs from `iac/infra/`; `make help` prints the raw index and
`iac/infra/docs/reference/make.md` annotates every row. There are no plane
verbs here — plan/apply/destroy happen driver-side through Orbit
(`tools/orbit`, stack `infra` in repo-root `orbit.yaml`).

## The loop

```sh
make env                       # once: envs/.env from the template
make fmt init validate test    # offline gate — no plane, no credentials
```

That is the whole local loop. A driver run (Floci or AWS) supplies the four
ledger maps plus the plane values from `envs/.env`; verify the plan it
prints before it applies.

## What the offline gate really runs

| Target | Action |
|--------|--------|
| `make env` | Copy `envs/.env.example` → `envs/.env` **if missing**; never overwrites |
| `make fmt` | `terraform -chdir=terraform fmt -check -recursive -diff` |
| `make init` | Remove `.terraform/terraform.tfstate`, then `init -backend=false -input=false` |
| `make validate` | `terraform validate` on the root and modules |
| `make test` | `terraform test` — the mocked contract tests |

The state-file removal matters: a plane run leaves an S3 backend record in
`.terraform/`, which a bare offline `init` would still consult.

## Failure modes

| Symptom | Cause | Fix |
|---------|-------|-----|
| `the emulator at … did not answer /_localstack/health` | Floci not running (driver-side probe) | `make -C ../.. floci-up`, rerun the driver |
| `CACHE_SUBNET_IDS is required`-style value errors | cache supplied without placement | set subnet IDs (Floci: `subnet-default-ap-southeast-2-a`) |
| Atlas key/project/CIDR error | Atlas supplied on AWS but values absent or malformed | fill the Atlas keys; project ID is 24-hex; CIDRs are explicit; on Floci Atlas is skipped |
| `make init` consults a backend | stale `.terraform/terraform.tfstate` | use `make init` — it clears the record first |
| plan still shows changes after apply | state ledger lost on Floci restart | driver-side state handling; re-run the driver plan |

## State and carrier — the boundary

The state bucket (`detectai-infra-tfstate-<account>`) and seeder role
(`detectai-infra-seeder`) are created on demand by whichever driver run needs
them; there is no bootstrap command in this directory. Their lifecycle
belongs to the driver (Orbit, `tools/orbit`) — do not reimplement or
hand-run them here.

## Cleanup

Locally, what this directory owns is the Docker twins: `docker compose down`
in each twin stack removes them. Terraform-managed plane resources are
removed by a driver-side destroy.

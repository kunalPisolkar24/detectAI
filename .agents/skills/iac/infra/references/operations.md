# Operations: run loop, failures, cleanup

Use this file to run and troubleshoot infra changes. Plane verbs are Orbit's — see the `orbit` skill (`cli.md`, `state.md`); nothing here replaces them.

## Local loop

```sh
cd iac/infra
make env                       # once
make fmt init validate test    # offline gate
```

A driver run (Floci or AWS) supplies the four ledger maps plus plane values from `envs/.env`. Read the plan it prints before it applies — ledger removals plan as destroys, and Atlas on AWS is real.

## Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| emulator did not answer `/_localstack/health` | Floci not running (driver probe, 2s timeout) | `make floci-up` from the repo root, rerun the driver |
| `CACHE_SUBNET_IDS is required` style error | cache/Aurora supplied without placement values | set subnet IDs in `envs/.env` (Floci: `subnet-default-ap-southeast-2-a`) |
| Atlas key/project/CIDR error | Atlas supplied on AWS with missing/malformed values | fill the Atlas keys (plane file, see [planes-and-values](planes-and-values.md)); 24-hex project ID; explicit CIDRs. On Floci Atlas is skipped — no fix needed there |
| `make init` consults a backend | stale `.terraform/terraform.tfstate` from a plane run | use `make init` — it clears the record first |
| plan still shows changes after apply | state ledger lost (Floci restart) | driver-side state handling — see `orbit` skill `state.md`; rerun the driver plan |

## State and carrier boundary

The state bucket (`detectai-infra-tfstate-<account>`) and seeder role (`detectai-infra-seeder`) are created on demand by whichever driver run needs them. Their lifecycle belongs to Orbit (the `orbit` skill), not to this directory. Do not reimplement or hand-run them here.

## Cleanup

- Docker twins: `docker compose down` in the twin stack (volumes `mongo_data`/`postgres_data` persist; remove explicitly if a clean slate is wanted).
- Plane resources: Orbit destroy only. Never hand-delete fabric resources on a plane.

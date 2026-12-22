# Seeding: planes, inputs, outputs, values flow

Use this file for the seeding mechanism only. A service's own keys, length floors, and boot fail-fast rules stay in that service's skill.

## The two planes

Disjoint by design: a key lives in the blob **or** in SSM, never both.

| Plane | Terraform | Lands at |
|---|---|---|
| Secret blob | `aws_secretsmanager_secret` + one `aws_secretsmanager_secret_version` (only when `blob` is non-empty) | `detectai/<service_slug>/secrets`, JSON-encoded, one version |
| SSM parameters | `aws_ssm_parameter` per entry, type `String` | `/detectai/<service_slug>/<KEY>` |

Every name derives from `var.service_slug`; nothing else is hardcoded.

## Inputs

| Variable | Required | Purpose |
|---|---|---|
| `service_slug` | yes | lowercase digits/hyphens (`^[a-z0-9]+(-[a-z0-9]+)*$`); every derived name comes from it |
| `blob` | no (`{}`) | secret key/values seeded as the JSON blob (sensitive) |
| `ssm_parameters` | no (`{}`) | non-secret config seeded as SSM parameters |
| `secret_recovery_window` | no (default `0`) | recovery window in days: `0` emulator/dev (destroy and reseed freely), 7–30 prod — the only legal values |
| `emulator_endpoint` | no (default null) | non-empty valid http(s) URL = emulator plane (Floci/LocalStack); empty/null = real AWS |
| `aws_region` | no (default `ap-southeast-2`) | region code; the emulator accepts any value |

Key names, plane assignment, and length floors are declared per service in `orbit.yaml` (each stack's `secrets_blob` / `ssm_parameters` components, `keys`/`optional_keys`) and validated by the service's boot — not here.

## Outputs

| Output | Carries |
|---|---|
| `secret_name` | `detectai/<slug>/secrets` — the name a service's runtime reads target |
| `ssm_parameter_prefix` | `/detectai/<slug>/` |
| `ssm_parameter_names` | full names of the seeded SSM parameters, sorted |

## How a stack gets its values

Values are driver-supplied — there is no values file in `iac/config/`. Each per-service stack in `orbit.yaml` (`secrets` layer: chats, document-parser, inference, payment-webhook, users, scheduler, workers) points `values` at that service's own `services/<service>/infra/environments/.env`; Orbit injects `TF_VAR_emulator_endpoint` on the floci plane and the recovery window from the plane (`0` on floci, the service's `SECRET_RECOVERY_WINDOW` on AWS). Verbs run through Orbit like every root: `check` → `plan` → `apply` → `verify` (fingerprints only, exits 1 on drift) against the `<service>-secrets` component, riding the stack's `<project>-<service>-seeder` role on real AWS. Secrets print only as lengths and fingerprints in driver receipts.

The backend is partial (`backend "s3" {}`): plane runs always go through the driver with its backend file, never a bare `init`.

## Offline gate

```sh
cd iac/config
make fmt init validate test
```

`terraform/tests/plane.tftest.hcl` (mocked AWS provider, plan-time only) asserts: the slug drives every derived name, config parameters land on the service prefix, an empty map seeds nothing, and the emulator plane still produces the routable secret name with a zero recovery window.

Because this one root serves every service, a change here lands on all of them — keep the mocked test as the contract and change it alongside any shape change.

Root overview: `iac/config/README.md`.

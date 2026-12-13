# Make Commands

Every target runs from `iac/infra/`; `make help` prints the raw index. The targets live in the `Makefile` (the offline gate). There are no plane verbs here — plan/apply/destroy happen driver-side once the Orbit wiring lands.

## The lifecycle at a glance

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>create envs/.env"]
    ENV --> GATE["make fmt init validate test<br/>offline gate"]
    GATE --> END(["end: ready for a driver run"])
```

## Offline targets — `Makefile`

| Target | What it does | Reach for it when |
|--------|--------------|-------------------|
| `make env` | Copy `envs/.env.example` → `envs/.env` and each `docker/*/.env.example` → `docker/*/.env` if missing | First run; never overwrites |
| `make fmt` | `terraform fmt -check -recursive -diff` | Before any commit |
| `make init` | Clear the recorded backend, then `init -backend=false` | Before validate or test |
| `make validate` | `terraform validate` on the root and modules | After a `.tf` edit |
| `make test` | `terraform test` — mocked contract tests | After a shape or contract change |
| `make help` | Print the target list | Looking for a verb |

None of these needs a plane or credentials.

## No plane verbs

The root's backend is partial on purpose: the driver always passes the plane's backend file at `init`, never a bare one, so there is deliberately no `make plan`/`apply`/`destroy` here. Until the Orbit wiring lands, this directory is verified only by the offline gate above.

## Next Steps

- **[Quick Start](../getting-started/quickstart.md)** — the main line, step by step
- **[Testing](../guides/testing.md)** — what the offline gates assert
- **[Terraform Layout](terraform.md)** — the files the driver feeds

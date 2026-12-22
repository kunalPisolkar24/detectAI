# State: buckets, snapshots, recovery

Use this file when a plan disagrees with a live plane (lost ledger, "N to add" while resources exist). Driver mechanics beyond these commands are external — CLI surface only.

## Layout

The driver composes a partial S3 backend per stack: bucket `detectai-<stack>-tfstate-<account>` (Floci: `detectai-<stack>-tfstate-000000000000`), created on demand — versioned on real AWS, self-healing if missing on Floci. State keys are per stack/plane (observability: `observability/terraform.tfstate` on AWS, `observability/floci/terraform.tfstate` on Floci). This is why a bare plane `init` is invalid: the backend file only exists inside a driver run.

## Snapshots (Floci only)

On Floci, `apply` writes a local snapshot after success, and `plan`/`apply` restore the latest snapshot automatically when the ledger is empty (a `note:` line; expect *No changes*). Floci forgets state contents on restart; the bucket self-heals, the ledger does not. On real AWS nothing is automatic — versioned S3 is authoritative and local snapshots would risk rolling it backwards.

Snapshots live under `~/.local/share/orbit/detectai/state/<stack>/floci/` (observability example: `…/state/observability/floci/`), with slug/plane metadata validated on restore.

## Commands

| Command | Purpose |
|---|---|
| `orbit state status --plane <plane> <stack>` | ledger present? list the last ten snapshots |
| `orbit state backup --plane <plane> <stack>` | manual snapshot (Floci `apply` already snapshots) |
| `orbit state restore --plane <plane> --file <path> --force <stack>` | restore a snapshot; `--force` overwrites a non-empty ledger |
| `orbit state recover --plane <plane> --yes <stack>` | generate imports from the live plane and apply them, adopting live resources into state |

## Recovery ladder (in order)

1. **Automatic restore** — after a Floci restart, just `plan`; expect *No changes*.
2. **`state restore`** — snapshot copied from another machine, ledger empty.
3. **`state recover`** — no snapshot exists: import live resources into state. The plan-guard verifies nothing would be duplicated (observability: 18 boards, 9 policies, 19 conditions, notification resources).
4. **Full teardown** — duplicated-plane incidents only; observability procedure: `iac/observability/docs/runbooks/recover-duplicate-dashboards.md`.

## Rules

- Never apply a plan that adds resources which already exist live. Restore or import the ledger first.
- Never bypass the plan-guard, and never hand-edit state.
- Fresh-machine warning (`… empty and no local snapshot exists`): check the plan before choosing restore vs. recover; on AWS, check S3 versions first — the ledger is probably there.

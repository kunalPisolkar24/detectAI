# Testing

One suite: black-box unit tests over exported APIs, faked transports, no Docker, no emulator, no network. There is no integration tree and no load rig — the prod config plane is exercised through fakes, and queue/users behaviour through fake SQS clients and `httptest` users servers.

| Question | Command |
|----------|---------|
| Does the whole module pass? | `make test` |
| Just the unit tree? | `make test-unit` |
| Coverage total over `./internal/...`? | `make coverage` |
| Gate (CI)? | `make coverage-check` |

`make test` is `go test ./...` — in practice the same tests as `make test-unit` (`go test ./tests/unit/...`), since `internal/` carries no test files. Green = exit 0.

```mermaid
graph TB
    START(["start: what should this verify?"]) --> CH{"choose the layer"}
    CH -->|"a function, mapping or codec"| U["make test-unit<br/>fakes, no Docker"]
    CH -->|"a config plane"| P["make test-unit<br/>AWS fakes, no emulator needed"]
    CH -->|"coverage gate"| C["make coverage-check<br/>fails below 95%"]
    U --> G{"exit 0?"}
    P --> G
    C --> G
    G -->|"yes"| PASS["green: move on"] --> END(["end"])
    G -->|"no"| FAIL["read the failing case,<br/>fix, rerun"] --> END
```

## Unit — faked, black-box

One folder per component under `tests/unit/`, package suffix `_test` over exported APIs. Pins: config resolve/fail-fast and both planes (dotenv grammar, env-over-file, prod merge + overlap refusal naming the Orbit command, Secrets/SSM adapter failures), consumer mapping (attributes win, body fallback, non-UUID `user_id` omitted, unmappable dropped, `invalid_argument` dropped, other errors propagated), sequential processor continuing past failures, poller deleting only successes and surviving receive/delete errors and backoff cancellation, SQS receive/delete mapping, usersclient headers/post/error typing, registry ARN lookup, Lambda routing (known/unknown/empty batch, boot-failure handler), lifecycle drain order, server drain, probe routes, null vs wired OTel boot against an in-process receiver, adapters starting once, delta temporality.

| Folder | Covers |
|--------|--------|
| `tests/unit/config/` | Resolve defaults/overrides/rejections, poll-batch fallback, OTel gate, dotenv grammar, dev/prod planes via fakes, factory flick |
| `tests/unit/consumers/` | registry lookup by ARN |
| `tests/unit/consumers/payments/` | mapping, body fallback, preview (non-UUID) user, drop rules, error propagation |
| `tests/unit/platform/queue/` | poller delete-only-successes, backoff cancel, error survival; SQS receive/delete |
| `tests/unit/platform/processor/` | order preservation, continue past failures |
| `tests/unit/platform/usersclient/` | wire shape, headers, transport/decode errors, oversize, Connect codes |
| `tests/unit/platform/observability/` | null boot leaves engine untouched; wired boot pushes all signals; defaults fallback; adapters start-once |
| `tests/unit/app/boot/` | Lambda handler routing (known/unknown/empty), boot/load failures, run serves until termination, lifecycle order |
| `tests/unit/app/server/` | listen failure, drain success/failure |
| `tests/unit/router/` | probe mounting + bodies |

## Coverage

`make coverage` = `go test -coverpkg=./internal/...` over the unit tree, prints the total. `make coverage-unit` is an alias. `make coverage-check` fails below **95%** — the CI gate (`.github/workflows/workers.yaml`, quality-assurance job runs vet then `make coverage-check`). `make coverage-html` writes `coverage.html`.

## What is not tested here

No live SQS, ElasticMQ, Lambda runtime, or users instance is touched by the suite. The queue→ingest path against real infrastructure is verified by hand ([Quick Start](../getting-started/quickstart.md)) and pinned contractually by [Queue and Users Contract](../reference/queue-and-users-contract.md).

## See also

- [Configuration](../getting-started/configuration.md) · [Make Commands](../reference/make.md)

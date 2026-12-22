# Testing: the unit-only tree, fakes, and the coverage gate

Use this file to pick a suite and place a new test. One suite exists. Pick the fake that answers the question.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes in, no emulator, no network beyond loopback | `make test-unit` |
| Does the whole module still compile and pass? | The same unit tree, module-wide | `make test` |
| Is coverage at the gate? | Unit tree instrumented over `./internal/...` | `make coverage-check` |

## Tree boundary

- `tests/unit/` is the only test tree. There is no `tests/integration/` tree, no load rig, and no k6 target in this service. Do not invent one in a change.
- Unit tests are black-box `*_test` packages over exported APIs. A unit test wires fakes at the seams and binds no AWS endpoint, no emulator, and no container.
- Mirror the source package inside `tests/unit/` when adding a test: `tests/unit/platform/queue/` for poller logic, `tests/unit/consumers/payments/` for mapping and drop rules, `tests/unit/config/` for Resolve and planes, `tests/unit/app/boot/` for runtime selection and Lambda routing, `tests/unit/router/` for the probe surface.
- Put a test that needs a live queue or a seeded plane nowhere today: no integration harness exists to receive it. State the gap instead of faking a green run.

## Fakes and seams

- Stub `contracts.Consumer` for processor and poller tests. Assert delivery order, continue-past-failure, and the failed-id list on the stub.
- Fake `queue.Queue` for poller tests. Assert that only successes reach `DeleteBatch`, and that receive and delete errors never stop the loop.
- Fake `queue.SQSClient` for adapter tests. Assert the recorded `ReceiveMessageInput` and the `DeleteMessageBatch` entries, including receipt handles.
- Serve the users service from an `httptest` server for payments and usersclient tests. Assert the path, the `x-api-key` and `Connect-Protocol-Version` headers, the base64 payload round-trip, and the error-code mapping from canned replies.
- Fake the Secrets Manager and SSM clients at the interfaces in `internal/config/adapters/interfaces.go`. Assert fetch inputs and returned maps; mock no SDK internals.
- Drive `Resolve` from a `mapSource` fake. Drive plane merging from the fake adapters, never from a live dotenv file or account.
- Substitute an in-process OTLP receiver over `httptest` for wired-boot tests. Assert all three signal paths arrive. Assert the null boot leaves a gin engine untouched.
- Set process env with `t.Setenv` for boot tests: flick selection, Lambda routing on known, unknown, and empty batches, and boot-failure handlers.

## Gates

- `make test-unit` runs `./tests/unit/...` only. Use it for logic iteration.
- `make test` runs `go test ./...` module-wide. Today that is the same unit tree; no other package carries tests.
- `make coverage` instruments `./internal/...` from the unit tree and prints the total. `make coverage-check` reruns it and fails below 95% total coverage. `make coverage-html` writes `coverage.html` from the same run.
- `go vet ./...` runs through `make vet`. Run it before handoff.
- The coverage gate needs no Docker, no emulator, and no network. Never claim it needs them, and never claim a green full run that was not executed.

## What actually skips

- Nothing skips. No test in this tree calls `t.Skip`, and no test is gated on Docker reachability, a live endpoint, or the presence of a file.
- A missing Docker daemon changes nothing for `make test`, `make test-unit`, or `make coverage-check`. Docker matters only for `make docker-up` and the image build, which are run paths, not test paths. See [running](running.md).

## Pinned behaviours worth not breaking

- The payments drop table: five unmappable shapes ack, a users `invalid_argument` acks, a users 5xx propagates. See [consumers](consumers.md).
- Delete-only-successes in the poller, including survival of receive and delete errors.
- Sequential order in the processor, including continuation past a mid-batch failure.
- Lambda routing: unknown queue fails all items, empty batch is a no-op, dropped messages return no batch failure.

[Back to the briefing](../SKILL.md)

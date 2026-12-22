# Observability: selection, recording matrix, logs, flush, and shutdown

Use this file for telemetry changes. One env var selects the realization. A blank endpoint means `NullTelemetry` with zero SDK objects and identical call sites.

## Selection and boot

- Return `NullTelemetry` when `OTEL_EXPORTER_OTLP_ENDPOINT` is blank. The null boot installs no otelgin middleware, and its `Flush` and `Shutdown` return nil.
- Require `NEW_RELIC_LICENSE_KEY` at 16 characters or more when the endpoint is set. `Resolve` enforces the floor; treat a shorter key as a boot failure, not a telemetry downgrade.
- Push all three signals over OTLP/HTTP with gzip. Build each URL as the endpoint minus one trailing slash plus the signal path (`/v1/traces`, `/v1/metrics`, `/v1/logs`).
- Carry the license key in the `api-key` header. Send no users API key.
- Inject each exporter into its adapter constructor. No adapter builds its own exporter.
- Start each adapter once with the shared resource. A second `start` call errors and fails the boot. Treat a double start as a wiring bug.
- Build one schemaless resource per process. Stamp `service.name` and `service.version` from config. Stamp both `deployment.environment` and `deployment.environment.name` with the flick value. Dashboards filter on these keys.
- Sample traces with a parent-based ratio sampler at `OTEL_TRACE_SAMPLE_RATIO`.
- Export metrics on a 15-second periodic reader. Pin delta temporality for counters and histograms; leave other instrument kinds cumulative.

## Contracts

- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Change a name only with the dashboard and alert change in the `iac-observability` stack.

| Instrument | Kind | Labels |
|---|---|---|
| `scheduler_jobs_total` | counter | `job`, `status` (`success`/`error`) |
| `scheduler_job_duration_seconds` | histogram | `job`, `status` |
| `scheduler_job_failures_total` | counter | `job`, `reason` (`api_call`) |
| `scheduler_downstream_requests_total` | counter | `procedure`, `code` |
| `scheduler_downstream_duration_seconds` | histogram | `procedure` only |

- The downstream `procedure` label is the last path segment of the users path (for example `Sweep`). The `code` label is `ok`, `internal`, `unavailable`, or `error`, or the Connect `code` from a non-2xx body when present.
- Treat every label value as a query contract. Rename a value only with the queries that read the value.

## Recording matrix

Record each verdict at its call site. The runner records job outcomes; the users client records downstream outcomes.

| Verdict | Recording |
|---|---|
| Job lookup succeeds | duration measured; on completion, jobs counter + duration histogram with `status=success` |
| Job returns an error | failures counter with `reason=api_call`, jobs counter + duration histogram with `status=error` |
| Unknown job name | no recording; the lookup fails before the span opens |
| Downstream encode or build failure | downstream counter with `code=internal` |
| Downstream transport or read failure, incl. cancellation | downstream counter with `code=unavailable` |
| Downstream response over 1 MiB | downstream counter with `code=internal` |
| Downstream non-2xx | downstream counter with the body's Connect `code`, or `code=error` |
| Downstream 2xx | downstream counter with `code=ok` |

- Open the `job` span with a `job` attribute. Bracket the job execution only: after lookup and timeout, before record-and-return.
- Record the downstream duration histogram on every `Post`, success or failure, with `procedure` only — never a `code` label.
- Duration values are seconds. The runner measures wall time around `job.Run`; the client measures around the whole `Post`.

## Logs

- Install a tee slog handler on a wired boot: one JSON handler to stdout, one OTLP bridge handler under the service name. Every `slog` record reaches both. Restore a plain stdout JSON handler at telemetry shutdown.
- On the null boot, `BootObservability` leaves a plain stdout JSON handler as the default. No bridge exists.
- Route boot (`log.Fatal` in `main`), server drain, and lifecycle messages through stdlib `log`. Those bypass the tee. Put job verdict logs in the runner through `slog` with `job`, `status`, `duration_ms`, and the result counters.
- Log no secret value, no API key, and no request body, at any level. A users non-2xx error detail is truncated to 256 bytes by the client before it can reach a log line.

## Flush and shutdown

- In service mode, shutdown drains in order: traces, metrics, logs. Join the three errors so every adapter runs even when an earlier drain fails. Cap each adapter drain at 5 seconds; boot bounds the whole telemetry drain at 15 seconds through the lifecycle.
- Clear the started provider before draining. A second shutdown call succeeds with nothing to drain.
- In Lambda mode there is no shutdown. The handler defers `Flush` on every invocation and logs a flush failure as a warning; the job result stands. Each adapter flush is capped at 5 seconds and all three join.
- Never fail a job on a telemetry recording path. Recording calls return no error to the runner or the client.

[Back to the briefing](../SKILL.md)

# Observability: gate, instruments, recording matrix, logs, and flush

Use this file for telemetry changes. One env var selects the realization. A blank endpoint means `NullTelemetry` with zero SDK objects and identical call sites.

## Selection and boot

- Return `NullTelemetry` when `OTEL_EXPORTER_OTLP_ENDPOINT` is blank. The null boot installs no otelgin middleware, and its `Flush` and `Shutdown` return nil.
- Require `NEW_RELIC_LICENSE_KEY` at 16 characters or more when the endpoint is set. `Resolve` enforces the floor; treat a shorter key as a boot failure, not a telemetry downgrade. See [config](config.md).
- `BootObservability` sets a JSON slog default to stdout first, on both boots. A wired boot then replaces it with a tee handler: the same JSON handler to stdout plus an OTLP bridge handler under the service name. Every slog record reaches both.
- Push all three signals over OTLP/HTTP with gzip. Build each URL as the endpoint minus one trailing slash plus the signal path.
- Carry the license key in the `api-key` header. Send no user API key.
- Inject each exporter into its adapter constructor. No adapter builds its own exporter.
- Start each adapter once with the shared resource. A second `start` call errors and fails the boot. Treat a double start as a wiring bug.
- Build one schemaless resource per process. Stamp `service.name` and `service.version` from config. Stamp both `deployment.environment` and `deployment.environment.name` with the flick value. Dashboards filter on these keys.
- Sample traces with a parent-based ratio sampler at `OTEL_TRACE_SAMPLE_RATIO`.
- Export metrics on a 15-second periodic reader. Pin delta temporality for counters and histograms; leave other instrument kinds cumulative.

## Contracts

- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Change a name only with the dashboard and alert change in the `iac-observability` stack.
- Label keys are `job` and `status` on job instruments, `job` and `reason` on the failure counter, and `procedure` plus `code` on downstream requests. The downstream duration histogram carries `procedure` only, never `code`.
- Job status values are `success` and `error`. The only failure reason is `message_failed`. Downstream codes recorded by this service are `ok`, `internal`, `unavailable`, and `error`, plus whatever Connect code a non-2xx users response carries, such as `invalid_argument`.
- Treat every label value as a query contract. Rename a value only with the queries that read the value.

## Recording matrix

Record at the call sites in the poller, the Lambda handler, and `usersclient.Post`. A batch is the unit of job recording; a message is not.

| Verdict | Recording |
|---|---|
| Batch processed, service or Lambda | `workers_jobs_total` and `workers_job_duration_seconds` once, with `job` and `status`; `error` when any message failed, `success` otherwise |
| Batch with at least one failure | `workers_job_failures_total` once per batch with `reason=message_failed`, never once per message |
| Deliberately dropped message | No failure recording. The drop returns nil, so the batch counts it as succeeded |
| Ingest attempt, any outcome | `workers_downstream_requests_total` with `procedure=IngestEvent` and the outcome `code`; `workers_downstream_duration_seconds` with `procedure` only |

- Open the `job` span with a `job` attribute equal to the consumer name. Bracket `processor.Process` only, once per batch, in both runtimes.
- Derive `procedure` as the last path segment of the downstream path. A new procedure name is a new metric series; coordinate it with the dashboards.
- Map downstream codes at the client: `ok` starts optimistically, `internal` covers encode, build, and oversize-response failures, `unavailable` covers transport and read failures, and a non-2xx body contributes its own Connect `code` value.
- Record no job or downstream counter for a Lambda batch routed to an unregistered queue. The handler logs a warning and returns all records as failures without opening a job span.

## Logs

- Log one `batch completed` info record per batch in both runtimes: consumer, status, message counts, and duration in milliseconds.
- Log a dropped message at warning with its message id, plus the event id when the users rejection carries one. Log a failed message at warning with consumer, message id, and error. Log receive and delete failures at warning in the poller.
- Route boot and server-shutdown messages through stdlib `log`. Those messages bypass the tee on a wired boot. Put verdict logs in the consumer, processor, and poller through `slog`.
- Log no message body, no payload, no API key, and no license key, at any level. A users error detail is already capped at 256 bytes by the client; add no body of your own beside it.

## Flush and shutdown

- Drain in order: traces, metrics, logs. Join the three errors so every adapter runs even when an earlier drain fails.
- Cap each adapter flush and drain at 5 seconds, derived from the caller's context. Boot bounds the whole telemetry drain at 15 seconds through the lifecycle budget.
- Clear the started provider before draining. A second shutdown call succeeds with nothing to drain.
- `Flush` pushes pending telemetry without tearing the providers down. Lambda mode defers it after every invocation and logs a warning on failure; the warm container keeps no shutdown hook.
- Restore a plain stdout JSON handler at service shutdown. Never fail a batch on a telemetry path: recording calls return no error to the caller.

[Back to the briefing](../SKILL.md)

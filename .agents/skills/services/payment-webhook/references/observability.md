# Observability: selection, recording matrix, logs, and shutdown

Use this file for telemetry changes. One env var selects the realization. A blank endpoint means `NullTelemetry` with zero SDK objects and identical call sites.

## Selection and boot

- Return `NullTelemetry` when `OTEL_EXPORTER_OTLP_ENDPOINT` is blank. The null boot installs no otelgin middleware and its shutdown returns nil.
- Require `NEW_RELIC_LICENSE_KEY` at 16 characters or more when the endpoint is set. `Resolve` enforces the floor; treat a shorter key as a boot failure, not a telemetry downgrade.
- Push all three signals over OTLP/HTTP with gzip. Build each URL as the endpoint minus one trailing slash plus the signal path.
- Carry the license key in the `api-key` header. Send no user API key.
- Inject each exporter into its adapter constructor. No adapter builds its own exporter.
- Start each adapter once with the shared resource. A second `start` call errors and fails the boot. Treat a double start as a wiring bug.
- Build one schemaless resource per process. Stamp `service.name` and `service.version` from config. Stamp both `deployment.environment` and `deployment.environment.name` with the flick value. Dashboards filter on these keys.
- Sample traces with a parent-based ratio sampler at `OTEL_TRACE_SAMPLE_RATIO`.
- Export metrics on a 15-second periodic reader. Pin delta temporality for counters and histograms; leave other instrument kinds cumulative.

## Contracts

- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Change a name only with the dashboard and alert change in the `iac-observability` stack.
- Metric label keys are `event_type`, `reason`, and `status`. Span attributes are `event_type` and `event_id`. Publish status values are `success`, `error`, and `timeout`. Body-error reasons are `unreadable` and `too_large`. Advisory reasons are `notification_id` and `addressable_id`.
- Treat every label value as a query contract. Rename a value only with the queries that read the value.

## Recording matrix

Record each verdict at its call site in `internal/handlers/paddle/`. A rejection records its own counter only.

| Verdict | Recording |
|---|---|
| Body unreadable | body-errors counter with `reason=unreadable` |
| Body over the bound | body-errors counter with `reason=too_large` |
| Signature failure | invalid-signatures counter, no labels |
| Envelope failure | envelope-rejections counter with `reason` equal to the comma-joined missing list |
| Advisory on a queued delivery | envelope-advisories counter with the advisory `reason`, once per advisory |
| Accepted delivery | received counter with `event_type` |
| Accepted delivery with unparsed type | unknown-event-type counter, no labels, in addition to received |
| Publish outcome | published counter and enqueue-duration histogram, both with `event_type` and `status` |

- Open the `process` span with `event_type` and `event_id` attributes. Bracket the publish call only.
- Record rejection verdicts with no app span and no received or published counter.
- Record publish status `timeout` only for the deadline verdict. See [delivery](delivery.md) for the partition rule.

## Logs

- Install a tee slog handler on a wired boot: one text handler to stdout, one OTLP bridge handler under the service name. Every slog record reaches both.
- Restore a plain stdout text handler at telemetry shutdown.
- Route boot and server-shutdown messages through stdlib `log`. Those messages bypass the tee. Put request-path verdict logs in the handler through `slog`.
- Log signature rejections with no header value. Log envelope rejections with the missing-field list. Log a 500 publish failure with the publish error. Log no 503 publish failure in the handler.
- Log no request body, no signature value, and no secret value, at any level.

## Shutdown

- Drain in order: traces, metrics, logs. Join the three errors so every adapter runs even when an earlier drain fails.
- Cap each adapter drain at 5 seconds, derived from the caller's context. Boot bounds the whole telemetry drain at 15 seconds.
- Clear the started provider before draining. A second shutdown call succeeds with nothing to drain.
- Never fail a request on a telemetry export path. Recording calls return no error to the handler.

[Back to the briefing](../SKILL.md)

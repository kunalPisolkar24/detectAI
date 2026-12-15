# Dashboards: templates, NRQL, layout

Use this file to add or change a board. Board wiring and placement: [architecture](architecture.md).

## Template format

Board JSON: `name`, `description`, `permissions` (`PUBLIC_READ_WRITE`), `pages[]`, each page `widgets[]`. A widget: `title`, `layout` (`column`/`row`/`width`/`height`), `visualization.id`, `rawConfiguration` whose `nrqlQueries[]` are `{accountId: "${account_id}", query}`. Gauges/billboards take optional `rawConfiguration.thresholds` (`warning`/`alert` color bands).

Visualizations in use: `viz.area`, `viz.bar`, `viz.billboard`, `viz.gauge`, `viz.line`, `viz.markdown`, `viz.stacked-bar`, `viz.table`.

## Hard rules

- Edit **both** templates. Dev twins hardcode `deployment.environment = 'dev'` and mirror prod panel-for-panel, titles suffixed ` (dev)`. `make test` fails on drift.
- Every query filters `deployment.environment` plus `service.name`, and carries `"accountId": "${account_id}"`.
- One concern per panel. (Counterexample on record: a shared axis hid Flare latency behind Spark — the inference charts are separate.)
- Confirm the plotted attribute actually flows before adding the panel (see [telemetry-pipeline](telemetry-pipeline.md)).

## Layout (asserted for web, followed everywhere)

- Tables full-width 12.
- Charts pair side by side at width 6; gauge rows four-up at width 3.
- Rows step 3 units (charts/gauges) or 4 (log tables).

## NRQL conventions

| Source | Shape |
|---|---|
| Golden signals | `FROM Span … WHERE span.kind = 'server'`, `rate(count(*), 1 minute)`, `percentage(count(*), WHERE error = true)`, `percentile(duration.ms, 50, 95, 99)` |
| Custom counters | `FROM Metric SELECT rate(sum(<name>_total), 1 minute)`, faceted by the label the code sets (e.g. `FACET status`, `FACET stage`) |
| Infra gauges | `FROM Metric SELECT average(…)` on exporter metrics (`pg_*`, `redis_*`, `rabbitmq_*`, `nodejs_*`, `container.*`) |
| Logs | `FROM Log` filtered on backticked `` `severity.text` `` |

## Add a board

1. Write `<name>/{prod,dev}.tftpl`; wire both `modules/dashboard` calls in `dashboards/<name>.tf` (tags via `scope`/`kind`/`env`).
2. Update `tests/dashboards.tftest.hcl` counts and twin-parity lists (see [testing](testing.md)).
3. Add the tour at `docs/services/<name>.md`.
4. Run the offline gate.

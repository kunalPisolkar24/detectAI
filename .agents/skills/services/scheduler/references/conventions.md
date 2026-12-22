# Conventions: contracts, vocabulary, construction, and realization

Use this file to place a new interface, constant, input, factory, error, or adapter. Each package separates contract, vocabulary, construction, and realization so one concern changes without editing the others.

## Contract: `interfaces.go`

- Declare the job seam once in `internal/jobs/contracts/interfaces.go`: `Job` and `Poster`. Two job subpackages and the runner consume it, so it lives in the shared contracts package, not beside one realization.
- Depend on the interface at call sites. `runner.Runner` holds `jobs.Poster`; job `Run` methods take `contracts.Poster`. Depend on the concrete type only at the construction site that builds it (`boot/wiring.go` builds `usersclient.Client`).
- Keep vendor types out of contract files. Transport interfaces in `internal/config/adapters/interfaces.go` name only the one SDK method each adapter calls (`GetSecretValue`, `GetParametersByPath`).
- Declare the plane contract in its owning package: `planes.Source` and `planes.Plane` in `internal/config/planes/interfaces.go`. Re-export `Source` as a `config` alias in `internal/config/interfaces.go`; callers spell `config.Source`.
- Assert satisfaction at compile time beside the realization: `var _ Telemetry = NullTelemetry{}`, `var _ observability.Telemetry = (*TelemetryService)(nil)`, and the `Source`/`Plane` assertions in `internal/config/interfaces.go`. Drift fails the build.

## Vocabulary: `constants.go`, `types.go`, `dtos.go`

- Put job names in `internal/jobs/contracts/constants.go`. Put paths in each job package's `constants.go`, unexported (`sessions.sessionCleanupPath`, `payments.paymentSweepPath`). Export a constant only when a second package consumes it, as the `jobs.*Name` re-exports do.
- `internal/jobs/types.go` and `internal/jobs/constants.go` re-export the contracts vocabulary (`Job`, `Poster`, `Parameters`, `Result`, the four names, the four job types) so the runner, boot, and tests spell `jobs.*`. Job subpackages import `contracts` directly. Add no duplicate vocabulary in a subpackage.
- Put shared types in `contracts/types.go` (`Parameters`, `Result`). Put parse shapes in the owning package's `dtos.go`: request/response pairs beside the job, `errorPayload` beside the users client error. `json` tags are the wire spelling.
- Put config defaults and floors in `internal/config/constants.go` (port, drain, timeouts, limits, `minCredentialChars`, `maxBatchLimit`, OTel defaults). Consume the constant from `Resolve`. Repeat no literal.
- Treat a constant as an external contract when a dashboard, a seeding stack, or the users service reads the value: instrument names, `SSMPrefix`, `SecretsName`, job names, label values. Change it only with the external change in the same commit.
- Put telemetry label values in `internal/platform/observability/constants.go` (`success`/`error`, `api_call`, `ok`/`internal`/`unavailable`/`error`) and instrument names in `internal/platform/observability/otel/constants.go`. See [observability](observability.md).

## Construction: `inputs.go`, factories, boot wiring

- Group construction inputs into one `Dependencies` struct per face: `runner.Dependencies`, `usersclient.Dependencies`. Group OTel boot inputs into `otel.Config`. Pass no long parameter lists.
- Give `Dependencies` groups no defaults. `boot/wiring.go` (`newCore`) supplies every collaborator explicitly from the frozen `Config`.
- Put plane selection in a factory: `factories.ConfigFactory.Create(flick)` in `internal/config/factories/config_factory.go` selects the dev or prod source. Put AWS base-config resolution in `NewAWSClientFactory`; build each vendor client inside its factory method and inject it into the adapter constructor.
- Convert resolved fields into collaborators only in `internal/app/boot/wiring.go`: `jobs.Parameters` from the batch, retention, lease, and environment fields; the users client from `UsersBaseURL` and `UsersAPIKey`; the runner from `JobTimeout` and `PaymentBatchTimeout`. Jobs and handlers receive build inputs, never a plane source.
- Fail construction loudly. A factory or wiring constructor returns an error and no partial collaborator. Boot stops on that error; Lambda returns it via `failedHandler`.

## Realization: adapters, planes, clients

- Fetch external plane state once, at construction. `NewDotEnvAdapter` parses the file at construction; `ProdSource` fetches both prod planes at construction. Serve lookups from memory after construction.
- Treat an adapter `Fetch()` result as read-only. Copy values before merging into a new source.
- Realize the disabled telemetry case as a class, not conditionals at call sites: `NullTelemetry` implements the full `Telemetry` contract, including no-op `Flush` and `Shutdown`. Runner and client code calls interface methods on both realizations.
- Inject the vendor client or exporter into the adapter constructor. Tests substitute fakes against the transport interfaces. No adapter constructs its own vendor client or exporter.
- Start each observability adapter once. A second `start` call errors. Telemetry shutdown tolerates a repeat call: the started provider is cleared before draining.
- Store collaborators in private fields. Expose a getter only when a caller needs the value: `Runner.Timeout` serves cron wiring today; `Runner.Names` exposes the registry for scheduler setup.
- Realize each job as a stateless struct value. `NewRegistry` registers values, not pointers, and keys them by `Name()`.

## Errors

- This service defines no per-package sentinel set. Wrap once at the owning boundary and format the outcome in the message.
- Wrap every config failure once in `*config.ConfigError` at `Load`. Boot and the Lambda `failedHandler` surface that one typed error.
- Return a typed struct where the caller acts on fields: `usersclient.Error` carries path, status, status code, downstream code, and truncated detail for non-2xx responses.
- Wrap execution failures in the runner (`runner: <name>: ...`) and decode failures in the job (`users: decode <path> response: ...`). The one `errors.Is` in-tree shields `http.ErrServerClosed` in the server.

## Files every package starts with

- Open the package with a `// Package <name> <one-line responsibility>` comment in one file of the package. Add the load-bearing constraint after the responsibility when one exists.
- Comment only the why that code cannot show. Delete comments that restate the code and delete commented-out code.
- Use `doc.go` only where the package comment needs its own file, as `observability/adapters/doc.go` does.
- Write a doc comment on every exported identifier, starting with the identifier name.
- Place `constants.go` beside the vocabulary, `dtos.go` beside the parser, and `inputs.go` beside the face. Skip empty barrel files.

[Back to the briefing](../SKILL.md)

# Conventions: contracts, vocabulary, construction, and realization

Use this file to place a new interface, constant, error, input, factory, or adapter. Each package separates contract, vocabulary, construction, and realization so one concern changes without editing the others.

## Contract: `interfaces.go`

- Declare the seam beside the realization. Depend on the interface at call sites; depend on the concrete type only at the construction site. The one standing exception is payments depending on the concrete `*usersclient.Client`.
- Keep vendor types out of consumer-facing contracts. `contracts.Message` carries no SDK type. The queue and adapter transport interfaces name the vendor methods they call, because the AWS SDK ships no service-wide interface: `queue.SQSClient`, `adapters.SecretsClient`, and `adapters.ParametersClient` each name the methods their realization calls.
- Declare the contract in the package that owns the vocabulary. `Consumer` lives in `internal/consumers/contracts/`. `Telemetry` lives in `internal/platform/observability/`. `Source` and `Plane` live in `internal/config/planes/`; `internal/config/interfaces.go` aliases `Source` and asserts the plane and adapter satisfactions at compile time.
- Assert satisfaction beside the realization. `var _ Telemetry = NullTelemetry{}`, `var _ observability.Telemetry = (*TelemetryService)(nil)`, and the asserts in `internal/config/interfaces.go` fail the build on drift.
- Fake the interface in tests. A Go fake satisfies the interface structurally and needs no inheritance.

## Vocabulary: `constants.go`, `types.go`, `dtos.go`, `errors.go`

- Put defaults and contract constants in the owning package's `constants.go`. Consume the constant from the wiring site. Repeat no literal.
- Keep file-local constants unexported. Export a constant only when a second package or an external system consumes the value: instrument names in `observability/otel/constants.go`, `adapters.SSMPrefix` and `adapters.SecretsName` in `internal/config/adapters/constants.go`, and `adapters.FlushTimeout`.
- Put timing budgets beside their owner as unexported constants: `bootBudget`, `telemetryBudget`, and `pollBackoff` in `internal/app/boot/constants.go`, the export interval and meter name in `observability/adapters/constants.go`. A budget another package must read gets exported, as `adapters.FlushTimeout` does.
- Put domain vocabulary in `types.go`: `queue.Message` beside its transport, `contracts.Message` beside the consumer contract. Neither carries a vendor type. `observability/otel/types.go` holds only aliases to the observability vocabulary.
- Put parse-shape and wire-shape structs in `dtos.go` beside their owner: `payments.payloadEnvelope` for the three-field body fallback, `usersclient.IngestRequest` and `ingestResponse` for the users wire. Treat `json` tags as the wire spelling; rename a tag only with the users-service change in the same commit. `Payload` is `[]byte` and marshals as base64.
- Define sentinels in the owning package's `errors.go`: `config.ConfigError` wraps every config failure at `Load`, and `usersclient.ErrInvalidArgument` marks the users rejection that must ack. `usersclient.Error.Is` matches the sentinel only when the Connect code is `invalid_argument`.
- Name a sentinel after the decision the caller takes. `ErrInvalidArgument` names the deliberate-drop decision in payments; the numeric status stays on `Error` for logging.
- The payments package has no `errors.go` by design. Mapping failures are inline `fmt.Errorf` values, and `Handle` classifies them by acking. Do not invent a sentinel the classification does not consume.

## Construction: `inputs.go`, factories, boot wiring

- Group construction inputs into one `Dependencies` struct per face: `queue.Dependencies`, `usersclient.Dependencies`, and `otel.Config`. Pass no long parameter list.
- Single-collaborator constructors take their arguments directly instead: `payments.NewPayments(client, environment)`, `queue.NewSQSQueue(client, url)`, and the adapter constructors. Reserve a `Dependencies` struct for faces with three or more collaborators.
- Give `Dependencies` groups no defaults. Wiring supplies every collaborator explicitly, including `BatchSize`, `Wait`, `Backoff`, and `IngestTimeout` for the poller.
- Convert resolved `Config` fields into collaborators only in `internal/app/boot/`. `newCore` in `wiring.go` is the single composition point for both runtimes: `BootObservability` first, then `usersclient.New`, then `payments.NewPayments`, then the registry. `startPollers` alone builds the SQS client, `SQSQueue`, and `Poller`. Handlers and consumers receive build inputs, never a plane source.
- Put plane selection in a factory. `ConfigFactory.Create(flick)` in `internal/config/factories/config_factory.go` selects the dev or prod source.
- Resolve the shared AWS base config once in `NewAWSClientFactory`. Build vendor clients inside factory methods and keep them method-local. `NewSecretsManagerAdapter` and `NewParameterStoreAdapter` construct the client and inject it into the adapter constructor.
- Fail construction loudly. A factory returns an error and no partial collaborator. Boot stops on that error.

## Realization: services and adapters

- Fetch external plane state once, at construction. `NewDotEnvAdapter` parses the file at construction. `NewProdSource` fetches both prod planes at construction. Serve lookups from memory after construction.
- Treat an adapter `Fetch()` result as read-only. Copy values before merging them into a new source; `DevSource` and `ProdSource` both copy into their own map.
- Realize the disabled telemetry case as a class, not as conditionals at call sites. `NullTelemetry` implements the full `Telemetry` contract, and `observability.Wire` installs engine middleware only when the realization offers it.
- Inject the vendor client or exporter into the adapter constructor. Tests substitute a fake client against the interface. No adapter constructs its own vendor client.
- Put shaping and fault translation at their own layers. `SQSQueue` maps SDK results into `queue.Message`; the poller owns delete-on-success; the processor owns sequential order and the failed-id list.
- Make adapter shutdown tolerate a repeat call. Each observability adapter clears its started provider before draining.
- Store collaborators in private fields. `boot.Core` is the standing exception: its exported fields are the shared dependency set both entrypoints draw from.

## Files every package starts with

- Open the package with a `// Package <name> <one-line responsibility>` comment in one of its files. Add the load-bearing constraint after the responsibility when one exists.
- Comment only the why that code cannot show. Delete comments that restate the code and delete commented-out code.
- Write a doc comment on every exported identifier. Start the comment with the identifier name. State the contract or the reason behind a constraint. `handlers/probes` is the standing exception: bare handlers, no package comment, no doc comments.
- Place `constants.go`, `errors.go`, and `interfaces.go` beside the realization they describe. Skip empty barrel files.

[Back to the briefing](../SKILL.md)

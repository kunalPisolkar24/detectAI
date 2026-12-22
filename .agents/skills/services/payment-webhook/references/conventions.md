# Conventions: contracts, vocabulary, construction, and realization

Use this file to place a new interface, constant, error, input, factory, or adapter. Each package separates contract, vocabulary, construction, and realization so one concern changes without editing the others.

## Contract: `interfaces.go`

- Declare the seam in `interfaces.go` beside the realization. Depend on the interface at call sites. Depend on the concrete type only at the construction site that builds the object.
- Keep vendor types out of contract files.
- Name only the vendor-client methods the realization calls in a transport interface. The SQS, Secrets Manager, and SSM client interfaces each name one method.
- Fake the interface in tests. A Go fake satisfies the interface structurally and needs no inheritance.
- Declare the contract in the package that owns the vocabulary. `planes.Source` and `planes.Plane` live in `internal/config/planes/interfaces.go`. `Telemetry` lives in `internal/platform/observability/interfaces.go`.
- Assert satisfaction at compile time beside the realization. `var _ Telemetry = NullTelemetry{}` and `var _ observability.Telemetry = (*TelemetryService)(nil)` fail the build on drift.

## Vocabulary: `constants.go`, `types.go`, `dtos.go`, `errors.go`

- Put shared defaults and contract constants in the owning package's `constants.go`. Consume the constant from the wiring site. Repeat no literal.
- Treat a constant as an external contract when a worker or a dashboard reads the value. Change the constant only with the external change in the same commit.
- Put domain vocabulary in `types.go`. Put parse-shape structs in `dtos.go` beside the parser. [validation](validation.md) owns the parse-contract rules for the events DTO.
- Treat `json` tags in `dtos.go` as the wire spelling. Rename a tag only with the producer change in the same commit.
- Keep file-local constants unexported. Export a constant only when a second package consumes the value, as `queue.SQSMessageCeiling` does at the router.
- Define one sentinel error set per package in `errors.go`. Map outcomes once at the handler with `errors.Is`. An unmatched publish error takes the generic 500 path.
- Name a sentinel after the outcome the caller acts on, not after the vendor error. `ErrEnqueueUnavailable` names the retry decision; the adapter owns the vendor codes.

## Construction: `inputs.go`, factories, boot wiring

- Group construction inputs into one `Dependencies` struct in `inputs.go` per face. Pass no long parameter list.
- Give `Dependencies` groups no defaults. Wiring supplies every collaborator explicitly.
- Put plane selection in a factory. `ConfigFactory.Create(flick)` in `internal/config/factories/config_factory.go` selects the dev or prod plane source.
- Resolve shared AWS base config once in `NewAWSClientFactory`. Build vendor clients inside factory methods and keep them method-local. `NewSecretsManagerAdapter` and `NewParameterStoreAdapter` construct the client and inject it into the adapter constructor.
- Fail construction loudly. A factory or wiring constructor returns an error and no partial collaborator. Boot stops on that error.
- Convert resolved `Config` fields into collaborators only in `internal/app/boot/wiring.go`. `NewPublisher(cfg)` binds the SQS client, adapter, and service from `QueueURL` and `PublishBudget`. `NewHTTPServer(cfg, handler)` binds the listen address from `Port`. `BootObservability` maps the OTel fields. Handlers and services receive build inputs, never a plane source.
- Change a knob in `Config`. Map the knob in boot wiring or in the owning factory. Pass the knob into the owning constructor.

## Realization: services and adapters

- Fetch external plane state once, at construction. `NewDotEnvAdapter` parses the file at construction. `NewProdSource` fetches both prod planes at construction. Serve lookups from memory after construction.
- Treat an adapter `Fetch()` result as read-only. Copy values before merging them into a new source.
- Start each observability adapter once. A second `start` call errors. [observability](observability.md) owns the signal specifics.
- Realize the disabled case as a class, not as conditionals at call sites. `NullTelemetry` implements the full `Telemetry` contract. Handler code calls interface methods on both realizations.
- Inject the vendor client or exporter into the adapter constructor. Tests substitute a fake client against the interface. No adapter constructs its own vendor client.
- Put shaping and the publish budget in the service. Put vendor fault translation in the adapter. `queue.Service` shapes and bounds the call; `SQSAdapter` maps SDK faults.
- Make shutdown tolerate a repeat call. Clear the started reference before draining.
- Depend on the concrete `*queue.Service` in the handler only because the handler reads `Budget()` to set `Retry-After`. Tests fake `queue.Queue` below the service and wrap the fake with `queue.NewService`.
- Store collaborators in private fields. Expose a getter only when a caller needs the value, as `Service.Budget()` serves the handler.

## Files every package starts with

- Open the package with a `// Package <name> <one-line responsibility>` comment in the first file of the package. Add the load-bearing constraint after the responsibility when one exists, as the server package comment does for drain-on-signal.
- Comment only the why that code cannot show. Delete comments that restate the code and delete commented-out code.
- Use `doc.go` only where the package comment needs its own file. One package in this service uses `doc.go`.
- Write a doc comment on every exported identifier. Start the comment with the identifier name. State the contract or the reason behind a constraint. `queue.Queue`, `queue.SQSClient`, `Shape`, `GroupKey`, and `Service.Publish` carry the pattern.
- Place `constants.go`, `errors.go`, and `interfaces.go` beside the realization they describe. Skip empty barrel files.
- Place `inputs.go` beside the face that consumes the group. Router and handler inputs sit in their own packages.

[Back to the briefing](../SKILL.md)

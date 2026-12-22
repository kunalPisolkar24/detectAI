# Conventions: contracts, vocabulary, construction, and realization

Use this file to place a new interface, constant, error, input, factory, or adapter. Each package separates contract, vocabulary, construction, and realization so one concern changes without editing the others.

## Contract: `interfaces.go`

- Declare the seam in `interfaces.go` beside the realization. Depend on the interface at call sites. Depend on the concrete type only at the construction site that builds the object.
- Keep vendor types out of contract files. The Mongo driver appears only behind `repository/chat.Repository` and `platform/db.Database`; AWS SDK types only behind the adapter client interfaces in `internal/config/adapters/interfaces.go`; Redis driver types only behind `store.Store`, `limiter.Limiter`, and `lock.Locker`; OTel types only behind `observability.Telemetry`.
- Name only the vendor-client methods the realization calls in a transport interface. The Secrets Manager and SSM client interfaces each name one method.
- Assert satisfaction at compile time beside the realization. `var _ services.Service = (*ChatService)(nil)`, `var _ Repository = (*Mongo)(nil)`, and `var _ Telemetry = NullTelemetry{}` fail the build on drift.
- Declare the contract in the package that owns the vocabulary. `planes.Source` and `planes.Plane` live in `internal/config/planes/interfaces.go`. `Telemetry` lives in `internal/platform/observability/interfaces.go`.

## Vocabulary: `constants.go`, types, `errors.go`

- Put shared defaults and contract constants in the owning package's `constants.go`. Consume the constant from the wiring site. Repeat no literal.
- Treat a constant as an external contract when a dashboard, a worker, or a caller reads the value. Instrument names in `internal/platform/observability/otel/constants.go` and cache keys and TTLs in `internal/platform/cache/keys/` carry this status. Change one only with the external change in the same commit.
- Put domain vocabulary in `internal/models/`: document shapes in `internal/models/chat/chat.go` and `message.go`, enum values beside them, limits and clamps in `internal/models/chat/constants.go` and `methods.go`.
- Treat BSON tags on the model structs as the stored spelling and proto field numbers as the wire spelling. Rename either only with every reader and writer in the same commit.
- Define the shared sentinel set once in `internal/models/errors.go`: `ErrNotFound`, `ErrInvalidCursor`, `ErrConflict`, `ErrUnavailable`. Map outcomes once at the handler with `errors.Is` in `internal/handlers/apierrors/`. Name a sentinel after the outcome the caller acts on, not after the vendor error.
- Keep package-local sentinels in the owning package's `errors.go`: interceptor refusals, lock contention, and the repository's unsettled-write error. Keep `ValidationError` in `internal/models/chat/errors.go`; validation helpers live beside the models they check in `validation.go`.

## Construction: inputs, factories, boot wiring

- Group construction inputs into one `Dependencies` struct per face. `router.Dependencies`, the chat service's `Dependencies`, and the boot `Dependencies` carry every collaborator explicitly; no group supplies defaults.
- Put multi-step inputs in `inputs.go` beside the face that consumes them: `internal/services/inputs.go` for RPC inputs, `repository/chat/inputs.go` for `ChatHistoryInput`, `router/inputs.go` for router wiring.
- Put plane selection in a factory. `ConfigFactory.Create(flick)` in `internal/config/factories/config_factory.go` selects the dev or prod plane source.
- Resolve shared AWS base config once in `NewAWSClientFactory`. Build vendor clients inside factory methods and inject them into adapter constructors. No adapter constructs its own vendor client.
- Build the cache plane in one place: `cache/setup.New` returns the `Plane{Entries, Limiter, Locker}` plus a disconnect func. Build the lock policy in `lock.NewPolicy`. Build the in-process flight group in `coalescer.NewFlightGroup`.
- Convert resolved `Config` fields into collaborators only in `internal/app/boot/`. `wiring.go` maps `Config` into the service, limiter limits, and HTTP server. Handlers and services receive build inputs, never a plane source.
- Fail construction loudly. A factory or wiring constructor returns an error and no partial collaborator. Boot stops on that error.
- Change a knob in `Config`. Map the knob in boot wiring or in the owning factory. Pass the knob into the owning constructor.

## Realization: services and adapters

- Fetch external plane state once, at construction. `NewDotEnvAdapter` parses the file at construction. `NewProdSource` fetches both prod planes at construction. `cache/setup.New` parses the endpoint at construction and builds a lazily dialing client. Serve lookups from memory or the lazy client after construction.
- Realize the disabled case as a class, not as conditionals at call sites. `NullTelemetry`, and the `Null` entries, store, limiter, and locker types, implement their full contracts. Call-site code is identical on both realizations.
- Put shaping and fault absorption in the service. Put vendor fault translation in the adapter. The repository classifies network and timeout faults as `ErrUnavailable`; the chat service absorbs cache faults and records them.
- Make shutdown tolerate a repeat call. Clear the started provider before draining.
- Store collaborators in private fields. Expose a getter only when a caller needs the value.

## Files every package starts with

- Open the package with a `// Package <name> <one-line responsibility>` comment in the first file of the package. Add the load-bearing constraint after the responsibility when one exists.
- Comment only the why that code cannot show. Delete comments that restate the code and delete commented-out code.
- Write a doc comment on every exported identifier. Start the comment with the identifier name. State the contract or the reason behind a constraint.
- Place `constants.go`, `errors.go`, and `interfaces.go` beside the realization they describe. Skip empty barrel files.
- Place `inputs.go` beside the face that consumes the group.

[Back to the briefing](../SKILL.md)

# Conventions: contracts, vocabulary, construction, and realization

Use this file to place a new interface, constant, error, input, factory, or adapter. Each package separates contract, vocabulary, construction, and realization so one concern changes without editing the others.

## Contract: `interfaces.go`

- Declare the seam in `interfaces.go` beside the realization. Depend on the interface at call sites. Depend on the concrete type only at the construction site that builds the object.
- Keep vendor types out of contract files. pgx and sqlc types stay behind the repository stores in `internal/repository/`; AWS SDK types only behind the adapter client interfaces in `internal/config/adapters/interfaces.go`; the Redis driver only behind `store.Store`, `limiter.Limiter`, and `lock.Locker`; OTel types only behind `observability.Telemetry`.
- Name only the vendor-client methods the realization calls in a transport interface. The Secrets Manager and SSM client interfaces each name one method.
- Assert satisfaction at compile time beside the realization. `var _ services.PaymentService = (*PaymentService)(nil)`, `var _ payments.PaymentEventRepository = (*payments.PaymentStore)(nil)`, and `var _ Telemetry = NullTelemetry{}` fail the build on drift.
- Declare the contract in the package that owns the vocabulary. `planes.Source` and `planes.Plane` live in `internal/config/planes/interfaces.go`. `Telemetry` lives in `internal/platform/observability/interfaces.go`. The cross-service use-case contracts (`AuthService`, `UserService`, `PaymentService`, `UsageService`, facades) live in `internal/services/interfaces.go`.
- Repository contracts sit one level below their stores: `internal/repository/auth/interfaces.go`, `payments/interfaces.go`, `usage/interfaces.go`. The cache wrappers in `internal/services/auth/cache/` satisfy the auth repository contracts they front and are what the auth services receive; `payments/cache/` satisfies the subscription-lister seam the payments service declares.

## Vocabulary: `constants.go`, types, `errors.go`

- Put shared defaults and contract constants in the owning package's `constants.go`. Consume the constant from the wiring site. Repeat no literal.
- Treat a constant as an external contract when a dashboard, a caller, or the scheduler reads the value. Instrument names in `internal/platform/observability/otel/constants.go`, cache keys and TTLs in `internal/platform/cache/keys/`, config defaults in `internal/config/constants.go`, and the status/outcome/limit strings in `internal/services/payments/constants.go` carry this status. Change one only with the external change in the same commit.
- Put domain vocabulary in `internal/models/`: user, session, and identity shapes in `internal/models/auth/`, payment shapes plus `Subscription.Entitled` in `internal/models/payments/`, usage shapes in `internal/models/usage/`. Models code imports no store, transport, or telemetry type.
- Treat proto field numbers as the wire spelling and SQL function signatures as the stored spelling. Rename either only with every reader and writer in the same commit. Handler `types.go` files alias proto types and `mapper.go` files own domain↔proto conversion; neither invents values.
- Define the shared sentinel set once in `internal/models/errors.go`: `ErrNotFound`, `ErrInvalidToken`, `ErrUnavailable`, `ErrEmailTaken`, `ErrConflict`, `ErrInvalidArgument`. Map outcomes once at the handler with `errors.Is` in `internal/handlers/apierrors/`. Name a sentinel after the outcome the caller acts on, not after the vendor error; `internal/repository/pgutil` owns the pg-error → sentinel translation (23505 conflict, 23503 foreign-key to not-found where wired, timeout/retryable to unavailable).
- Keep package-local sentinels in the owning package's `errors.go`: the use-case set in `internal/services/errors.go` (`ErrInvalidInput`, `ErrInvalidCredentials`, `ErrLimitExceeded`, the OAuth outcomes), payment-local `ErrInvoiceUnavailable` and `ErrSubscriptionLocked`, interceptor refusals, `lock.ErrLockHeld`, and password `ErrTooLong`/`ErrInvalidHash`.

## Construction: inputs, factories, boot wiring

- Group construction inputs into one `Dependencies` struct per face. `router.Dependencies`, each handler's `Dependencies`, each service's `Dependencies`, and the cache wrappers' dependency structs carry every collaborator explicitly; no group supplies defaults.
- Put multi-step inputs in `inputs.go` beside the face that consumes them: `internal/services/inputs.go` for RPC inputs (`RegisterInput`, `ProcessBatchInput`, `SweepInput`, `CleanupInput`), `internal/repository/auth/inputs.go` for `TouchSessionInput` and `RegisterOAuthUserInput`, `internal/router/inputs.go` for router wiring. Put payload parse shapes in `dtos.go` beside the parser (the Paddle event DTO in `internal/services/payments/`, provider DTOs in the platform clients).
- Put plane selection in a factory. `ConfigFactory.Create(flick)` in `internal/config/factories/config_factory.go` selects the dev or prod plane source.
- Resolve shared AWS base config once in `NewAWSClientFactory`. Build vendor clients inside factory methods and inject them into adapter constructors. No adapter constructs its own vendor client.
- Build the cache plane in one place: `cache/setup.New` returns the `Plane{Store, Locker, Limiter}` plus a disconnect func. Build the lock policy in `lock.NewPolicy`. Build the in-process flight group in `coalescer.NewFlightGroup`.
- Convert resolved `Config` fields into collaborators only in `internal/app/boot/`. `wiring.go` maps `Config` into the database, cache plane, verifier, geo locator, and downstream clients (installing each `Null` when unconfigured); `services.go` maps it into services, cache wrappers, interceptors, and the HTTP server. Handlers and services receive build inputs, never a plane source.
- Fail construction loudly. A factory or wiring constructor returns an error and no partial collaborator. Boot stops on that error.
- Change a knob in `Config`. Map the knob in boot wiring or in the owning factory. Pass the knob into the owning constructor.

## Realization: services and adapters

- Fetch external plane state once, at construction. `NewDotEnvAdapter` parses the file at construction. `NewProdSource` fetches both prod planes at construction. `cache/setup.New` parses the endpoint at construction and builds a lazily dialing client. Serve lookups from memory or the lazy client after construction.
- Realize the disabled case as a class, not as conditionals at call sites. `NullTelemetry`, the `Null` cache store/limiter/locker, `geo.Null`, and the chats/inference/Paddle `Null` clients (which answer `unavailable`) implement their full contracts. Call-site code is identical on both realizations.
- Put shaping and fault absorption in the service or cache wrapper. Put vendor fault translation in the adapter: Paddle HTTP statuses map in the Paddle client, pg errors map in `pgutil.Wrap`, and the payments service absorbs enrichment and invalidation faults with a warning.
- Make shutdown tolerate a repeat call. Clear the started provider before draining.
- Store collaborators in private fields. Expose a getter only when a caller needs the value.

## Generated code

- Never hand-edit `internal/platform/db/sqlc/` or `proto/**/*.pb.go` / `*connect/` output. Change the query or migration and run `make sqlc-generate`; change the proto and run `make proto-sync` / `buf generate` in `proto/`. A generated-code diff with no source diff is a build break, not a change.
- Vendored wire types under `proto/chats/` and `proto/inference/` are copies owned by their home services. `make proto-sync` re-copies them and rewrites only the `go_package` option; edit the home service, then sync.

## Files every package starts with

- Open the package with a `// Package <name> <one-line responsibility>` comment in the first file of the package. Add the load-bearing constraint after the responsibility when one exists.
- Comment only the why that code cannot show. Delete comments that restate the code and delete commented-out code.
- Write a doc comment on every exported identifier. Start the comment with the identifier name. State the contract or the reason behind a constraint.
- Place `constants.go`, `errors.go`, and `interfaces.go` beside the realization they describe. Skip empty barrel files.
- Place `inputs.go` beside the face that consumes the group.

[Back to the briefing](../SKILL.md)

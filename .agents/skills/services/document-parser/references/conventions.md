# Conventions: why files are split this way

Use this file to place a new type, default, error, input, or adapter. Each module separates five concerns: contract, vocabulary, construction, realization, transport. The separation lets one concern change without editing the others.

## Contract: `interfaces.py`

- Declare the seam in `interfaces.py` beside the realization. Depend on the Protocol. Depend on the concrete class only in the factory or wiring site that constructs the object.
- Use `Protocol` for seams. A test fake satisfies a Protocol structurally. A fake needs no inheritance.
- Keep vendor types out of the contract file. The observability contract imports no OTel type. The config adapters' client contracts name only the boto3 methods the adapter calls.
- Import a heavy optional dependency at the point of use. `boto3` imports inside `AWSClientFactory.create_client`. `botocore` exceptions import inside each AWS adapter fetch method. A dev boot pays no AWS import cost. A null-observability boot pays no OTel import cost.
- Use `TYPE_CHECKING` imports for type-only references that would cycle or pull a framework into a contract module. See `observability/inputs.py`.

## Vocabulary: `types.py`, `constants.py`, `errors.py`

### Types

- Put domain vocabulary in `types.py`. Put wire vocabulary in `dtos.py`. Never import a DTO into processing. Never return a DTO from a service.
- Use `StrEnum` when a value crosses a boundary. Cross-boundary values in this service: `DocumentMime`, `DeploymentEnvironment`, `RejectionReason`, `ExtractionOutcome`. A renamed cross-boundary value breaks every external query on the old value.
- Use `@dataclass(frozen=True, slots=True)` for value objects that cross a layer boundary: outcomes, results, inputs, knobs, the deadline.
- Name a type at the boundary where the type earns a distinct meaning. `FilePart` exists because a parsed upload part differs from raw request bytes.

### Constants

- Define each default once in the owning package's `constants.py`. Import the constant in `Settings`, in `inputs.py` defaults, and in factories. Repeat no default literal in logic.
- Treat a public constant as a contract when an external system queries the value: instrument names, attribute keys, the API key header name, plane names and prefixes, OTLP paths. Change a contract constant only with the external change in the same commit.
- Keep file-local knowledge private. Use a module-level `_UPPER` name for compiled regexes, signature tables, and logger-name lists. Promote a constant to public only when a second module imports the value.
- The DOCX body part name lives in `app/processing/constants.py`, not in validation or extraction. Two packages consume the value. One definition serves both.

### Errors

- Define one error hierarchy per module in `errors.py`. Name the base after the module concern: `DocumentValidationError`, `ExtractionError`, `ConfigError`.
- Raise a typed verdict for every expected failure. Reserve untyped exceptions for programming errors.
- Chain with `raise ... from error` when converting a caught exception into a verdict.
- Make the message carry the caller's remedy when the caller can act: config fetch errors name the plane and the fix; `TooLargeError` names the limit; `UnsupportedTypeError` names the diagnosed MIME.
- Keep internal causes out of generic wire details. The wire detail constants in `handlers/constants.py` stay generic. The verdict message stays internal unless the mapping table in [api](api.md) exposes the message.

## Construction: `inputs.py`, factories, `build_*` functions

- Group construction parameters into one frozen dataclass. Pass one grouped input to a service constructor. Pass no long parameter list.
- Name knob groups `Build*Input`. A knob default imports the owning `constants.py` value. One field may default to `None` when the factory owns the fallback object: `BuildExtractionServiceInput.cleaning_knobs` defaults to `None` and the factory substitutes `CleaningKnobs()`. Callers override only the knobs a test or a boot needs.
- Name collaborator groups `*Dependencies`. Dependency groups carry no defaults. Wiring supplies every collaborator explicitly.
- Put plane selection in a factory. `ConfigFactory.create` selects dev or prod from the flick. `AWSClientFactory` builds boto3 clients on the default credential chain and requires `AWS_REGION`.
- Put default assembly beside the service class as a `build_default_*` function. `build_default_service` orders the validation registry. `build_default_extraction_service` keys the extraction registry. `build_observability_service` selects the null or wired realization.
- Convert `Settings` to build inputs only in `boot/wiring.py` and in `boot/lifecycle.py` for observability. Strategies and services receive build inputs, never `Settings`.

## Realization: `service.py` and `adapters/`

- Give a service one grouped `*Dependencies` constructor argument. Store collaborators in private fields. Expose a read-only property only when callers or tests must observe the registry, as the `strategies` properties do.
- Fetch external state once, at adapter construction. Config adapters fetch in `__init__` and return a copy on each `fetch()` call. Return no reference to the internal dict.
- Start each observability adapter once. A second `start()` call raises `RuntimeError`. Treat a double start as a wiring bug, not a recoverable state.
- Make shutdown idempotent. Clear the started reference before draining. Guard a failing drain so shutdown continues with the remaining adapters.
- Realize the disabled case as a class, not as conditionals at call sites. `NullObservability` implements the full contract with no SDK objects. `DevConfig` and `ProdConfig` implement one `ConfigProvider` contract. Call sites branch on neither plane nor enabled state.
- Inject the vendor client or exporter into the adapter constructor. Tests substitute plain fakes against the Protocol. No adapter constructs its own vendor client.

## Transport: `dtos.py`, `mapper.py`, `verdicts.py`

- Put the wire shape in `dtos.py` as a pydantic model. Field order in the DTO is the response order.
- Put domain-to-wire conversion in `mapper.py`. The mapper reads the processed domain object and the upload filename. The mapper computes derived wire fields such as `text_length`.
- Put verdict-to-HTTP conversion in `verdicts.py`. The mapping raises `HTTPException` with the status and detail from the table in [api](api.md).
- Transport refusals raised before processing use `TransportRejection` from `handlers/errors.py`. The type carries the observability reason, the status, and the detail. `RequestTelemetryMiddleware` settles the refusal.

## Files every module starts with

- Open every Python file, except `app/main.py`, with a one-line module docstring. State the responsibility. State the load-bearing constraint when one exists.
- Comment the why. Delete comments that restate the code. Delete commented-out code.
- Export the public surface from `__init__.py` with `__all__`. Keep `config/adapters/__init__.py` and `config/factories/__init__.py` empty. Those subpackages stay private behind `ConfigFactory` and the `config` barrel.

[Back to the briefing](../SKILL.md)

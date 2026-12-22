# Conventions: why files are split this way

Use this file to place a new contract, input, constant, error, or realization. Each slice separates five concerns: contract, vocabulary, construction, realization, transport. One concern changes without editing the others.

## Contract: `interfaces.py`

- Declare the seam in `interfaces.py` beside the realization. Depend on the `Protocol`. Depend on the concrete class only in the wiring site that constructs the object.
- A test fake satisfies a `Protocol` structurally. A fake needs no inheritance.
- Keep vendor types out of contract files. The observability contract imports no OTel type at runtime. The tokenizer contract names ids and offsets, not the tokenizer library type.
- A port stays narrow. The engine port is score plus warmup. The analysis port is analyze, stream, and begin draining. Widen a port only when a second caller needs the method.

## Vocabulary: `types.py`, `constants.py`, `errors.py`

### Types

- Put domain vocabulary in `types.py`. Put wire vocabulary in proto messages. Never return a proto message from the analysis use case. Never import a proto message into `app/inference/`.
- Use `StrEnum` when a value crosses a boundary. Cross-boundary values in this service include the deployment environment.
- Use `@dataclass(frozen=True, slots=True)` for value objects that cross a layer boundary: inputs, events, regions, verdicts, loaded models, runtime bundles.

### Constants

- Define each default once in the owning package's `constants.py`. Consume the constant from `Settings`, inputs, and factories. Repeat no default literal in logic.
- Treat a public constant as a contract when an external system queries the value: instrument names, attribute keys, signal paths, plane coordinates, the API key header name. Change a contract constant only with the external change in the same commit.
- Keep file-local knowledge private. Promote a constant to public only when a second module imports the value.

### Errors

- Define one error hierarchy per plane. Name the root for the plane: `InferenceError` for analysis planes, `ConfigError` for config, `ArtifactError` for artifacts.
- Raise a typed error for every expected failure. Reserve untyped exceptions for programming errors.
- Chain with `raise ... from error` when converting a caught exception into a typed error.
- Let the message carry the operator remedy for boot faults: config errors name the plane coordinate and the fix; load errors name the model.
- Keep internal causes out of generic wire details. The wire mapping in [api](api.md) decides which messages reach the client.

## Construction: `inputs.py` and grouped dependencies

- Group construction parameters into one frozen dataclass. Pass one grouped input to a constructor. Pass no long parameter list.
- Name knob groups `Build*Input` and collaborator groups `*Dependencies` / `*Input` per slice. Dependency groups carry no defaults. Wiring supplies every collaborator explicitly.
- Put plane selection in `ConfigFactory`. Put client construction in `AWSClientFactory`. Put per-model runtime assembly in `build_runtime` and `app/boot/assembly/wiring.py`.
- Put default assembly beside the service it builds. `build_runtime` owns pool creation per model. `build_observability_service` selects the null or wired realization.
- Convert `Settings` to build inputs only in `app/boot/assembly/wiring.py` and the observability build input. Services and strategies receive grouped inputs, never `Settings`.

## Realization: `service.py` and `adapters/`

- Give a service one grouped dependencies constructor argument. Store collaborators in private fields.
- Fetch external state once, at adapter construction. Config adapters fetch in `__init__` and return a copy on each `fetch()` call. Return no reference to the internal dict.
- Start each observability adapter once. A second `start()` raises `RuntimeError`. Treat a double start as a wiring bug, not a recoverable state.
- Make shutdown idempotent. Clear the started reference before draining. Guard a failing drain so shutdown continues with the remaining adapters.
- Realize the disabled case as a class, not as conditionals at call sites. `NullObservability` implements the full contract. `DevConfig` and `ProdConfig` implement one `ConfigProvider` contract. Call sites branch on neither plane nor enabled state.
- Inject the vendor client, session, exporter, or tokenizer into the adapter constructor. Tests substitute plain fakes against the `Protocol`. Logic under test constructs no vendor client.

## Lazy and type-only imports

- Import `boto3` inside `AWSClientFactory.create_client`. Import `botocore` exceptions inside each AWS adapter fetch method. A dev boot pays no AWS import cost.
- Use `TYPE_CHECKING` imports for type-only references that would cycle or pull a framework into a contract module. See `app/observability/inputs.py` and `app/observability/types.py`.

## Transport: servicer, mapper, error mapping

- Put wire shapes in proto. Field numbers are the contract.
- Put domain-to-wire conversion in `app/handlers/inference/mapper.py`. The mapper owns normalization, percentages, and progress coalescing.
- Put error-to-status conversion in `app/handlers/inference/errors.py`. The mapping owns status, detail rule, the detail cap, and the failure mark.

## Files every module starts with

- Open every Python file, except `app/main.py`, with a one-line module docstring. State the responsibility. State the load-bearing constraint when one exists.
- Comment the why. Delete comments that restate the code. Delete commented-out code.
- Export the public surface from `__init__.py` with `__all__`. Keep adapter subpackage `__init__.py` files empty. Those subpackages stay private behind the owning package barrel.

[Back to the briefing](../SKILL.md)

# Architecture: placement and boot decisions

Use this file to decide where new code belongs and what boot must do. Read the code for the current file inventory.

## Placement rules

- Declare routes only under `app/api/v1/routes/`. Controllers live under `app/handlers/`. A route file declares the path, the methods, and the `response_model`. A route file performs no parsing, no validation, and no mapping.
- Translate verdicts to HTTP only in `app/handlers/extract/verdicts.py`. Put no HTTP status in processing code.
- Put admission and extraction behind the `DocumentProcessor` contract in `app/processing/interfaces.py`. Handlers depend on the contract, not on `DocumentProcessingService`.
- Put an external system behind an adapter in the owning package. Inject the client or exporter. Depend on a Protocol at the seam, never on the vendor type, outside the adapter.
- Put a shared default in the owning package's `constants.py`. Consume the constant from `Settings`, inputs, and factories. Repeat no literal.
- Add a public name to the package `__init__.py` and to `__all__` in the same change. Skip the barrel only for a private subpackage such as `config/adapters/` and `config/factories/`.

## Dependency direction

- `api` depends on `handlers`. `handlers` depends on processing contracts and transport types. Processing depends inward on validation and extraction contracts.
- Processing imports observability contracts, inputs, and types only. Processing imports no observability adapter and no OTel type.
- Only `app/observability/` imports `opentelemetry`. Keep OTel imports inside that package.
- Config and observability serve boot. Config resolves values. Observability records outcomes. Neither layer calls the HTTP handlers.

## Boot sequence

`boot/lifecycle.py` performs these steps in this order:

1. Read the deployment flick from the environment.
2. Resolve `Settings` once from the selected config plane.
3. Store the settings in `app.state.settings`.
4. Configure the JSON logger (`observability/logger.py`) from the settings: level plus service/version/environment identity.
5. Build observability from a `BuildObservabilityInput`.
6. Store observability in `app.state.observability`.
7. Build the processing service from the settings and store the service in `app.state.document_processing_service`.
8. Yield to serving.
9. In a `finally` block, call `observability.shutdown()` if step 5 produced an observability object.

Do not move step 2 into a request handler. Do not re-resolve settings per request. Do not build a second processing service per request.

## Wiring rule

`boot/wiring.py` is the only production site that converts `Settings` fields into build inputs. Change a knob in `Settings`. Map the knob in `boot/wiring.py`. Pass the knob into the owning `Build*Input` in `app/processing/`. Do not read `Settings` inside a strategy.

## State rule

Handlers read shared objects from `request.app.state`. Handlers construct no config provider, no observability service, and no processing service. Tests replace `app.state` entries to substitute fakes.

## Precedence on conflict

Code wins. `docs/` explains current behaviour. `specification/` records past decisions. Report a code-versus-docs conflict; do not silently rewrite code to match a stale doc.

[Back to the briefing](../SKILL.md)

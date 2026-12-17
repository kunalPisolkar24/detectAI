---
name: web
description: DetectAI's web — Next.js frontend, BFF, auth, UI (services/web). Use when working anywhere in that tree — features, components, hooks, services, types/constants placement, or app routes. Reference implementation: features/upgrade.
---

# Web

## Placement

- `features/<feature>/components/` — feature UI. Props-only = presentational.
- `features/<feature>/hooks/` — React hooks (queries, mutations, lifecycle, orchestration).
- `features/<feature>/services/` — IO only: API/SDK calls, polling, handler registries.
- `features/<feature>/utils/` — pure helpers. Side-effect helper only when shared by 2+ hooks.
- `interfaces.ts` — interfaces only. `types.ts` — type aliases only. Per layer: feature root, `components/`, `hooks/`, `services/`.
- `constants.ts` — shared/cross-file constants. Single-file private constants stay local.
- `app/` — route composition + metadata only. Client boundary low, inside the feature.

## Hooks

- Generally one custom hook per `.tsx` file; that hook composes the leaves.
- Extract a custom hook when a component has >2–3 states, >1 `useEffect`, or multiple coordinated hooks. Below that, keep hooks inline.
- Large hook → single-responsibility leaf hooks + thin facade/composer. Facade keeps the original API.
- Composer hooks own cross-hook orchestration (router, queries, mutations). Leaves own one query, effect, subscription, or action each.
- Presentational components may own local UI state (and its hook) below the threshold; never server state or domain side effects.

## Components

- Extract repeated shell/loading/error markup as feature-local components.
- Reuse existing components (e.g. landing `PricingPlans`) instead of duplicating UI per feature.
- Promote to `components/common/` only for a stable cross-feature abstraction — not merely for having two callers.

## Hygiene

- Delete zero-consumer code (grep types/constants/helpers); ignore `slop/`.
- Cross-feature reuse stays in the owning feature; update imports, don't relocate shared code during a feature-scoped refactor.
- Verify: `pnpm exec tsc --noEmit`, `pnpm lint`, `pnpm build`. No test script exists in `services/web`.

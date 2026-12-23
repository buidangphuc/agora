# fe-platform agent guide

AI-ready frontend platform template: shared packages plus a Next.js app shell, with conventions enforced by commands.

- Read `docs/agents/frontend.md` (guidelines) before writing UI, and `docs/agents/catalog.json` for every component (props, variants, sizes, client or server) and token name. The catalog is generated from code (`npm run catalog`); never edit it by hand.
- Run `npm run check` before reporting done; facts in `docs/agents/project.md`.
- Decisions: `docs/ADR/`. Changing a published package (`tokens`, `ui`, `contract`, `gateway-server`): follow `docs/governance/` (changeset required, breaking and deprecation rules). Token authority: `packages/tokens/src/tokens.mjs`; origin of the starting values: `docs/tokens-starting-values.md`.
- Build screens from `@fe-platform/ui` components; do not hand-roll buttons, fields, dialogs, toasts or tables. Components take `variant`/`size`, never `className` or `style`. Client components (Select, Checkbox, Dialog, Toast) carry `"use client"`; add it to any file that uses hooks or Radix.
- Style only with token-backed Tailwind utilities (`bg-surface-card`, `text-text-primary`, `p-4`, `rounded-lg`); no hex, no `[...]` values. New colour pairs go in `packages/tokens/src/pairs.mjs`.
- Layers inside an app: `page.tsx` and server actions orchestrate, `*View.tsx` renders from props, `domain/` is pure, `lib/` loads (ADR-0007; checked by `npm run boundaries`). Multi-step client flows use `useStepperEngine`; a single async action uses `useAsyncAction`, never a boolean in-flight flag (ADR-0008). A change that adds a screen or flow writes its design from `docs/design-template.md`; a new ADR starts from `docs/ADR/0000-template.md`.
- Dependency direction: app, then features, then `packages/ui`, then `packages/tokens`; packages never import from an app; public routes never import internal code.
- Fetch data only through a service map built with `createClients` of `@fe-platform/contract` and `gatewayTransport` of `@fe-platform/gateway-server` (server side; gateway :8080, `GATEWAY_URL`), as in `templates/app/lib/clients.ts`. Template code never imports `@connectrpc/*`, `@bufbuild/*` or a path under `src/generated`; client components never import `gateway-server`, `session/guest-guard` or `lib/session`. `contract` stays free of react, next, Node and server-only (ADR-0010). Failures arrive as `ApiError` (`kind`). Copy `app/(public)/products` for a data-backed page.
- `packages/contract/src/generated` is gitignored: run `npm run proto` after a clone and after a proto change; `npm run proto:check` fails when it is stale.
- No disable comments without a reason; no hand edits to generated code.

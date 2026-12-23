---
name: web
description: Build or edit UI in agora `packages/web` (shared ui package, tokens, contract, gateway-server, session, analytics, Next template). Use for any screen, component, token or data-fetching change there, or "làm màn hình" in packages/web. Not for screens of one app in `apps/`.
---

# packages/web UI work

Rules live in the repo; this skill only routes. Do not copy rules here.

1. Read `packages/web/AGENTS.md`, then `docs/frontend/agents/frontend.md`.
2. Look up components, props, variants and token names in `docs/frontend/agents/catalog.json`. A missing component or variant is added to `packages/web/ui` or `packages/web/tokens`, not styled around.
3. Copy a reference page: `packages/web/template/app/(public)/products` for data-backed pages, `packages/web/template/app/(public)/shop/checkout` for forms and `packages/web/template/app/(internal)/dashboard` for tables.
4. From `packages/web/`, run `npm run check` until it exits 0 (steps and fixes in `docs/frontend/agents/project.md`). After changing a component or token run `npm run catalog`; after a proto change run `npm run proto`.
5. Changing a shared package: follow `docs/frontend/governance/contributing.md`.
6. Never add a disable comment or edit generated code to get green.

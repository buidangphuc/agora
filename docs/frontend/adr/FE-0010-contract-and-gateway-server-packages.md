# FE-0010: A platform-neutral contract package and a server-only gateway package

Status: accepted, 2026-12-23. Supersedes `packages/api-client` of FE-0003 (the choice of Connect-ES stays) and its place in FE-0004, FE-0006 and FE-0007. Extends FE-0009.

Concern: boundary, tooling

Change: `openspec/changes/archive/2026-12-23-shared-frontend-packages`

## Context

The buyer, seller and admin apps each generated the same Connect client and held the same gateway helpers and view mappers word for word: about 100 declarations, 900 lines. `@fe-platform/api-client` could not replace them: it covered 9 services, imported `server-only`, and no app used it.

## Decision

- `@fe-platform/contract` SHALL hold the only generated TypeScript client, for every proto package a frontend uses (`@fe-platform/contract/platform/<domain>/v1/<domain>_pb` and `_connect`). It is generated from `contracts` into the gitignored `src/generated`; the apps have no `buf.gen.yaml` and their `npm run proto` runs the one of this package.
- It also holds `createClients(services, transport)`, `ApiError` and the `ErrorInfo` reason readers, `ActionResult`, Vietnam-time formatting, and the view types and mappers that at least two apps share (`@fe-platform/contract/views/*`).
- The contract package SHALL run outside a browser, Next and Node, so that a mobile app can use it: it imports only `@bufbuild/protobuf`, `@connectrpc/connect` and its own files, and the caller passes in the transport and the media URL resolver.
- `@fe-platform/gateway-server` SHALL hold the server-only helpers: bearer and client IP forwarding, the transport, refresh, revoke, the session token reader, gateway config and the request cache. The app passes in what differs, such as the cookie name.
- Each app keeps its own service map in `src/lib/gateway/client.ts`, so an app holds only the clients it calls. RPC functions, server actions and screens stay in the apps.
- The words of an enum SHALL stand once per language in `views/labels/vi.ts` and `en.ts` and be read through `labelOf` of `views/labels`, with Vietnamese as default. The tables import the enums as types only.
- Neither package SHALL hold a business rule: no eligibility, price, limit or permission decision (ADR-0020 of the platform). A status label or a field mapping is presentation.
- Something moves into a package only when two apps hold it word for word, or it differs only in a name that becomes a parameter.
- `src/lib/gateway/{refresh,revoke}.ts`, `src/lib/requestCache.ts` and `src/lib/action-result.ts` remain as one-line re-exports, because specs and test mocks name those paths. `src/lib/gateway/*` also re-exports the view types its functions return. New code imports from the packages.

## Alternatives considered

- **Extend `api-client`:** it is server-only by design and would mix transport with types a mobile app needs.
- **One client map for all apps:** the buyer app would carry admin services.
- **A `domain` package:** buyer and seller share about 40 lines of domain code.
- **Commit the generated code:** a second copy that can drift, against ADR-0021 of the platform.

## Hard constraints

- No import of `react`, `next`, `server-only`, a Node builtin, a concrete transport or another `@fe-platform` package in `packages/web/contract`, types included.
- No import of `@fe-platform/gateway-server` in a client component.
- Import a subpath (`/errors`, `/action-result`, `/views/orders`) in client code. The package has no barrel for views, so a page does not load every message.
- Images copy `packages/web/contract/src/generated` from the build context. Run `npm run proto` before `docker build`.

## Verification

- `packages/web/checks/src/boundaries.test.mjs`: rules `contract-imports-platform` and `client-imports-server-only`, run by `npm run boundaries`.
- `packages/web/contract/src/platform-neutral.test.ts`: every import of the package, generated code included, a relative import that leaves the package included, and no Node or browser global.
- `packages/web/contract/src/date-time-usage.test.ts`: only `date-time.ts` formats a date.
- `packages/web/gateway-server/src/transport.test.ts`: the anonymous fallback, its place in the interceptor chain and the timeout, against a local HTTP server.
- `packages/web/scripts/proto-check.mjs`: the local generated code is current.
- `contracts/consumer_codegen_test.sh`: generates once and type-checks the package and the three apps.
- `tools/asdlc/tests/test_agora_env.py`: the tools generate in this package.

## Consequences

- A proto change is generated once for all frontends, and one mapper change reaches every app in the same commit.
- An app that starts to use a new proto package adds it to `packages/web/contract/buf.gen.yaml`.
- Reopen the split when a mobile app exists and needs something that is now in `gateway-server`.

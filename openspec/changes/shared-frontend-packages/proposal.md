## Why

The buyer, seller and admin apps each generated the same gateway client and held the same gateway helpers and view mappers word
for word, about 900 lines per copy. The spec even required the copies to stay identical, so every fix was made three times.

## What Changes

- `fe-platform/packages/contract`: the one generated TypeScript client for all services, the client factory, error helpers with
  the `ErrorInfo` reason reader, and the view types and mappers that at least two apps share. It runs without Next, React and Node.
- `fe-platform/packages/gateway-server`: the server-only helpers (auth and client IP forwarding, transport, refresh, revoke,
  session token reader, config, request cache).
- The three apps drop their generated output, their `buf.gen.yaml` and their copies. `@fe-platform/api-client` is removed.
- Codegen for the frontends runs once, in the contract package; the feature environment, red-first gate and CI follow.

## Capabilities

### Modified Capabilities
- `frontend-session-client-context`: the client IP interceptor exists once in a shared package instead of as three identical copies.

## Impact

- `team-frontend`, `team-frontend-seller`, `team-frontend-admin`, `fe-platform`, `scripts/`, one CI workflow.
- No request, header, cookie, route, text or environment variable changes.

## Non-goals

Moving RPC functions, server actions, screens or UI components; a mobile app.

## Non-functional requirements

The generated code stays gitignored. The images still copy it from the build context, so `npm run proto` runs before a build. The
contract package imports only `@bufbuild/protobuf` and `@connectrpc/connect`, enforced by a boundary rule and a test.

## Data classification

No data is collected, stored, logged or sent beyond what the apps already send to the gateway. The client IP and user agent are
forwarded by the same rules as before.

## Threat model

none - no new trust boundary. The bearer and the client IP are still added on the server only: the shared package imports
`server-only`, and the boundary check fails on an import of it in a client component.

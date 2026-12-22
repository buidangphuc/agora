---
"@fe-platform/contract": minor
"@fe-platform/gateway-server": minor
"@fe-platform/session": minor
"@fe-platform/checks": minor
---

`@fe-platform/api-client` is replaced by two packages. `@fe-platform/contract` is platform neutral: the generated client for every service, `createClients(services, transport)`, `ApiError`, the `ErrorInfo` reason readers, `ActionResult`, Vietnam-time formatting and shared view mappers. `@fe-platform/gateway-server` is server-only: transport, auth and client IP forwarding, refresh, revoke, session token and request cache. The boundary checker gains `contract-imports-platform`.

## Migration

- `import { ApiError, toApiError } from "@fe-platform/api-client"` becomes the same import from `@fe-platform/contract`.
- Proto types and enums come from `@fe-platform/contract/platform/<domain>/v1/<domain>_pb`.
- `createGatewayClients(opts)` becomes `createClients({ listing: ListingService }, gatewayTransport(opts))` with a service map in the app.
- `gatewayRefresh` of `@fe-platform/session` is gone; use `refreshSession` of `@fe-platform/gateway-server`.

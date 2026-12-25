## Why

Several web settings do nothing: `OTEL_SERVICE_NAME` and `FLAG_ENTITY_SALT` have no reader that matters, and compose passes public URLs at run time
although the image fixes them at build time. The seller terms page shows another version than the one a seller accepts. A Vietnamese name in the token
is shown garbled, `/api/suggest` hides an outage, and the same files are copied between the apps.

## What Changes

- `decodePrincipal` reads the token as UTF-8.
- `OTEL_SERVICE_NAME` leaves the web apps; `getVariant`, `ExperimentExposure` and `FLAG_ENTITY_SALT` leave the buyer app.
- Compose passes the public URL of the buyer app as a build argument of the buyer and the seller image, and no longer passes run-time values without
  effect. Each README says which setting is read at build and which at run time.
- The seller terms version is a constant, and the legal page shows the same version, `2026-11-02`.
- `/api/listings` of the buyer app goes; `/api/suggest` answers 502 when the gateway call fails.
- `useRouteRetry`, `LinkButton`, the image URL function and the global style sheet of the shop apps live once in `packages/web`.
- The template shows product images; gap G1 closes.

## Capabilities

### Modified Capabilities
- `buyer-ai-surfaces-ui`, `frontend-legal-pages`, `ui-design-tokens`, `ui-discovery`, `frontend-session-continuity`, `frontend-quality`

## Impact

`apps/{buyer,seller,admin}`, `packages/web`, `infra/compose/services.yaml`, `docs/frontend`. No contract, event or database change. Rebuild the three
web images.

## Non-goals

- The hand-off origins (`NEXT_PUBLIC_BUYER_APP_URL` in the buyer app, `NEXT_PUBLIC_SELLER_APP_URL` in the seller app) stay at run time, because a
  feature environment sets them per port.
- `OrderStatusBadge`, the login form, the dispute actions and the buyer `LinkButton` stay per app, because they differ.
- The `.env.example` files are changed by the owner.

## Non-functional requirements

- No new dependency and no new request.
- The style sheet of the shop apps gives the same rules as before.

## Data classification

No new data is collected, stored or sent. The log line of `/api/suggest` holds no query.

## Threat model

- One public route less. The token is still verified by the gateway; the web only reads it for display and for guards.

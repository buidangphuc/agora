## Why

`/shop/<owner id>` and `/shop/<slug>` answered 200 with the loading screen and redirected inside the page. Next.js then adds `<meta http-equiv="refresh" content="1;url=...">`, and the client can not cancel it: one second after it was drawn the page loaded again. A buyer who added a combo in that second had it in the cart but never saw "Đã thêm combo", and a slow machine showed the loading screen for the whole second. Seen in the scenario `C1 Adding an available combo puts every listing in the cart` on dev on 2027-01-01.

## What Changes

- The address is decided in a layout, which renders outside the boundary of `loading.tsx`, so the server answers 307 before anything is drawn. `listing/[id]` decides its 404 the same way.

## Capabilities

### Modified Capabilities
- `shop-screens`

## Impact

`apps/buyer`, route `/shop/[id]`. No contract or setting changes.

## Non-goals

- `/chat/[id]` and `/checkout`, which also redirect below a loading screen.

## Non-functional requirements

- Performance: one lookup of the shop for the layout, the page and the metadata of a request.

## Data classification

Public: the address of a shop.

## Threat model

- An open redirect through the query or a forged path header: the target path is built from the shop id of the answer, only the query is taken over, and the middleware overwrites `x-pathname` of a client.

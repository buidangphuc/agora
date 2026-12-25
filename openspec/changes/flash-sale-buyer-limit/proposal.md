## Why

One buyer can take every unit of a flash sale: the campaign has a stock cap, but no limit per person.

## What Changes

- A campaign has `per_buyer_limit`, the units one buyer gets at the sale price. 0 means no limit, which is what today's campaigns have.
- `ReserveFlashSaleStock` gets the buyer and refuses with the new reason `buyer_limit`.
- `GetActiveFlashSale` answers for the signed-in user: it tells how many units are left, and answers "no sale" once they are used up, so the buyer can still buy at the regular price.
- Preview and checkout refuse a cart over the limit with `FLASH_BUYER_LIMIT` and the allowed number, before anything is held.
- The admin form, the admin edit form and the seller form have the field. The product page shows the limit. The checkout asks to lower the quantity.
- The erasure of a user empties the buyer of the holds.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `flash-stock-contract`: the fields and the fourth refusal reason.
- `flash-stock-hold`: the limit in the reserve and in the active sale.
- `flash-sale-admin`: the limit in create and edit.
- `order-advertised-price`: the refusal at checkout.
- `promotion-user-erasure`: the buyer id of the holds.
- `seller-marketing-hub`: the field of the seller form.
- `ui-product-detail`: the text of the limit.
- `ui-cart-checkout`: the text of the refusal.
- `gateway-service-runtime`: the allowed number passes the gateway.

## Impact

`contracts/platform/promotion/v1`, `promotion` (migration `0010_flash_buyer_limit`), `order`, `packages/go/pkg/grpcx` (metadata of a refusal), `packages/web/contract` (reads that metadata), `edge/gateway` (forwards that one key), `apps/admin`, `apps/seller`, `apps/buyer`.

## Non-goals

- Recognising a buyer with several accounts.
- A limit in the cart: the cart takes any quantity, the checkout decides.

## Decisions

- The limit counts units, not orders.
- The buyer of the read comes from the principal, so nobody can ask what another buyer bought. The gateway and `order` already forward the user on this call.
- The buyer of the reserve is a request field, because the call is made as the service `order`.
- An empty buyer on a limited campaign is `INVALID_ARGUMENT`, not a refusal reason: it is a mistake of the caller.
- Holds from before the migration have no buyer and count for nobody. The migration rewrites no row.

## Non-functional requirements

- Performance: one more sum per reserve and per signed-in read of a limited campaign, over an index on campaign and buyer. A campaign without a limit costs no extra query on the read.
- Availability: no new call between services.
- Compatibility: additive contract.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `flash_sale_holds.buyer_id` | `promotion_db` | personal | count the units of one buyer | as the hold: 30 days after a release or expiry; a sold hold stays until the user is erased, then the id is emptied |

No log line carries the buyer id.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Purchases of a buyer | Information disclosure: another user reads how many units were bought | the user is the principal, never a request field |
| Sale stock | Tampering: parallel checkouts pass the limit together | the count runs under the campaign lock |
| Limit | Elevation: a caller reserves without a buyer | the RPC is service-only and refuses an empty buyer on a limited campaign |

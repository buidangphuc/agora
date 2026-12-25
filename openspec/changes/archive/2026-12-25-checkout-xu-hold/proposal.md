## Why

A buyer has one xu balance (change `xu-one-account`) but cannot use it. An order that takes xu needs more than a price reduction: the xu
must leave the account before the orders exist, be split over the orders without losing one, and come back exactly once when an order
ends unpaid.

## What Changes

- `promotion` gets service-only calls `GetXuBalance`, `HoldXu`, `BindXu` and `ReleaseXu`. A hold takes xu from the oldest lots, one hold per
  order. An unbound hold ends after 15 minutes; a bound hold ends only by a release.
- A return fills the lots the xu came from, with their old date. Xu of a lot that has expired meanwhile come back once in a new lot of
  30 days. Xu of such a 30-day lot that has expired are not renewed.
- `CreateOrder` takes `xu_amount` and an optional `expected_total_amount`. Xu are the last reduction and also cover the shipping fee. The
  amount is split over the orders in proportion to what each still costs, exactly.
- The checkout saga holds the xu after the quote and binds them after the vouchers. `order_sagas.xu_held` is set before the call.
- An order cancelled before payment owes its xu back: at once for a single cancel, by the sweep otherwise.
- `PreviewCheckout` shows balance, usable xu and the price with xu, and holds nothing. When `promotion` cannot answer, it says that xu are
  not available.
- The erasure empties the user id of the holds and deletes their lots.

## Capabilities

### New Capabilities
- `checkout-xu-hold`: xu are held for a checkout, split over its orders and given back when an order ends unpaid.

### Modified Capabilities
- `promotion-user-erasure`: the holds of an erased user lose the user id.

## Impact

`contracts/platform/{order,promotion}/v1` (additive), `contracts/testdata/refusal-reasons.json`, `contexts/growth/promotion` (migration `0007`),
`contexts/ordering/order` (migration `0006`), `e2e`. No setting. No new pair of calling services: `order` already calls `promotion`.

## Non-goals

- No screen sends xu yet.
- A paid order with xu loses its price breakdown, a cancelled paid order does not give xu back, and the seller of a cash-on-delivery order
  is short by the xu. The changes that follow in the same backlog close these three.
- Nothing is stored per order line.

## Non-functional requirements

- Parallel checkouts never spend a xu twice; hold, release, sweep and expiry of one user do not deadlock (one lock order).
- The preview waits at most 1 s for the balance.
- A cancel stays within its 2 s budget; the sweep repeats a release that did not finish.

## Data classification

personal data: user id, order ids and xu amounts of a hold. The user id is emptied when the user is erased; order ids and amounts stay with
the order. Logs carry order and saga ids, never a user id.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Xu balance | Tampering: parallel checkouts spend the same xu | Account row lock; xu leave the lots at the hold |
| Xu balance | Elevation of privilege: a user calls the hold or release calls | Service principal with `promotion.reserve`; not routed at the gateway |
| Xu balance | Tampering: a repeated release returns xu twice | The hold is closed in the transaction that returns the xu |
| Price | Tampering: the buyer pays less than shown, or more | `expected_total_amount` and `XU_AMOUNT_CHANGED`; nothing is lowered silently |
| Checkout | Denial of service: `promotion` is down | A checkout without xu makes no xu call; owed releases wait for the sweep |

## Rollout and rollback

`promotion` first, then `order`. Nothing is in production: the rollback is the previous version after the open holds are released.

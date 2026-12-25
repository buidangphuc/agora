## Why

The seller of a cash-on-delivery order collects only the cash. The part that the buyer paid with xu, and the platform share of a voucher,
never reach the seller, because `payment` holds no payment for such an order. A return of it gives no xu back either.

## What Changes

- `OrderCompleted` carries `xu_amount` and `platform_discount_amount`. For an order never paid online `payment` credits their sum to the
  seller once, as the new entry type `COD_PLATFORM_SHARE`. The payout hold covers it.
- A return of such an order is valued once: `order` splits its amount into cash, xu and voucher share by the rule of `xu-refunds`, stores the
  parts and writes the new event `CodPlatformShareReversed` in the same transaction. This happens at the first of: the seller says the money
  was paid outside; 3 days after the approval; a ruling for the buyer. A valued return can no longer be rejected.
- `payment` takes the reversed part back as `COD_SHARE_REVERSAL`, whichever of the two events comes first.
- `order` returns the xu part to the buyer with the new call `ReturnXu` of `promotion`, at once and then by a sweep until it succeeds.
- Both apps show the parts of a return: the cash the seller owes, and the xu that Agora returns.

## Capabilities

### New Capabilities
- `cod-platform-share`: the platform share of a cash-on-delivery order, its reversal, and the xu of its returns.

## Impact

`contracts/platform/{order,payment,promotion}/v1` (additive), `contexts/ordering/order` (migration `0009`), `contexts/payment/payment`
(migration `0008`), `contexts/growth/promotion`, `contexts/messaging/notification`, `edge/gateway` (list of internal calls),
`packages/web/contract`, `apps/buyer`, `apps/seller`, `e2e`. No new setting, topic, consumer group or pair of calling services.

## Non-goals

- A commission on cash-on-delivery orders: there is none, as before.
- The cash itself: the seller still returns it outside the system.
- `GetOrderSettlement` stays an answer about payments and does not list the share; the wallet does.

## Non-functional requirements

- Completion and reversal give the same balance in either order, and a redelivered event changes nothing.
- With `promotion` down a return keeps its state, and the xu follow once.

## Data classification

personal data: `cod_shares` and `cod_share_reversals` hold the seller id with amounts, like `wallet_ledger`, and are kept as long.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Platform money | Tampering: a seller completes a sale that never happened to earn the share | The payout hold; the admin's look of `checkout-xu-ui` |
| Platform money | Tampering: a seller rejects a return after the xu went back | A valued return cannot be rejected |
| Xu account | Elevation of privilege: a user calls `ReturnXu` | Service principal with `promotion.reserve` only; not routed at the gateway |

## Rollout and rollback

`promotion` and `payment` first, then `order`, then the apps. Nothing is in production: the rollback is the previous version.

## Why

A sale is held for 7 days from the payment, but a buyer can return for 15 days from the completion. So a seller can take the money out while the order can still come back, and the marketplace pays the refund. Step M2 of `plans/core-entities/shop.md`; the owner decided on 2026-12-27 that a plan fee may be paid from held money.

## What Changes

- The lifecycle sweep of `order` sends `OrderReturnsClosed` once per order, when it is completed, its return window has ended and no return is open.
- `payment` holds the proceeds of an order until that event. `PAYOUT_HOLD_DAYS` and `PAYOUT_HOLD_WINDOW` go away.
- A plan fee draws on the whole balance, held money included. A fee that was taken after a payout request does not block that payout.
- `GetWalletBalance` also returns the withdrawable and the held amount, and the seller app shows them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `seller-payout-holdback`
- `seller-fee-charge`
- `payment-service-runtime`
- `payment-payout-obligations`
- `order-receipt-completion`
- `monetization-contract`
- `promotion-plan-billing`
- `seller-plan-ui`
- `payout-kyc-gate`

## Impact

Contract: `OrderReturnsClosed`, two fields of `GetWalletBalanceResponse`. Migrations: `order` 0002, `payment` 0002. Release order, one release with `banned-seller-money`: `platform`; `dev`: `payment` first and healthy, then `identity growth ordering community edge seller admin`; `staging`: all of `identity growth ordering payment community edge seller admin` in one call (the contracts check names every caller of `order` and `payment`, and the e2e needs the new `order` and `payment` together). `payment` has to understand `OrderReturnsClosed` before `order` sends it: an older `payment` skips the type and commits, while `order` has marked it as sent, so that money stays held for good. `dev` keeps this by the two calls. One call to `staging` does not: ArgoCD updates the services of a call independently of each other. After the promotion, clear `returns_closed_at` of the orders that `order` marked before the last old `payment` pod was gone, so that the sweep sends the event again.

## Non-goals

- A release date for held money: `payment` does not know it, and an open return has none.
- Money of a banned seller: change `banned-seller-money`.
- Taking money back from a seller who was paid before a dispute ended. A rejected return counts as open for 7 days and `order` does not see disputes, so a dispute that lasts longer can end in a refund after the money was released. That stays a debt of the wallet (accepted in `plans/core-entities/shop.md`).

## Non-functional requirements

- The sweep reads at most 100 orders per pass through a partial index.
- The held amount of a seller stays one query, and a page of payouts one query for all rows.
- A rollback of `payment` below this version needs the mark of the orders of that time cleared, so that the event is sent again.

## Data classification

Order id, seller id and times. No new personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Proceeds | Tampering: a return is requested while the sweep closes the order | Both lock the order row; the request checks the mark and the window again under the lock |
| Proceeds | Tampering: a credit arrives after the release | The release is stored by order id without a credit |
| Wallet | Elevation: a fee and a payout at the same time overdraw | The lock per seller covers both |
| Payout | Denial of service: a held amount that is never released | An approved return of an order paid in cash counts as closed once its share is settled |

## Why

Xu can be held, settled and returned, but no screen offers them. A farm of accounts could also turn xu into the income of its own shop, and
nobody would see it before the money leaves.

## What Changes

- The checkout step "Thanh toán" has a switch "Dùng xu". The choice is `xu=1` in the URL, and every number comes from `PreviewCheckout`.
- An account can spend xu only after its first completed order that cost money. `order` checks it for the checkout and the preview, and the
  screen says why xu cannot be used yet. Earning is not limited.
- A checkout of 0 dong shows no payment methods and leads to the order. The order page says that the order is being confirmed until it is paid.
- The order pages show the xu used. The cancel dialog and the return form name the money and the xu that come back.
- The xu page links spent and returned xu to their orders and gives the rules.
- The payout queue shows the xu income of a seller in the last 30 days and marks a high one. Nothing is blocked automatically.
- The admin card shows xu held, spent, returned and expired. Metrics and an alert cover xu that wait to go back.

## Capabilities

### New Capabilities
- `checkout-xu-ui`: buyers use xu at the checkout, and admins see who earns from them.

## Impact

`contracts/platform/{order,payment,promotion}/v1` (additive), `contracts/testdata/refusal-reasons.json`, `contexts/ordering/order`,
`contexts/payment/payment`, `contexts/growth/promotion`, `packages/web/contract`, `apps/buyer`, `apps/admin`, `infra/observability`,
`infra/gitops/platform/monitoring`, `docs/runbooks`, `e2e`. New optional settings of `payment`: `PAYOUT_XU_REVIEW_PERCENT` (30) and
`PAYOUT_XU_REVIEW_MIN` (1000000).

## Non-goals

- A field for a part of the xu: the switch uses all that fit.
- A cap per order, and signals from devices, addresses or phones.
- A stop of a payout: an admin decides.

## Non-functional requirements

- With `promotion` down the checkout works without xu.
- The payout queue runs one more query per page, whatever the number of rows.
- Metrics carry no user, order or return id.

## Data classification

personal data: none new. The admin sees sums per seller id, which the queue shows already.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Xu | Elevation of privilege: a new account spends through the API | `order` refuses it with `XU_FIRST_PURCHASE_NEEDED` before anything is held |
| Platform money | Tampering: a farm shops in its own shop with xu | First purchase with money, the payout hold, and the mark in the queue |
| Buyer | Tampering: another total than shown is booked | The form sends the xu and the total of the preview; a difference is refused |

## Rollout and rollback

`promotion`, `payment` and `order` first, then the apps. Nothing is in production: the rollback is the previous version.

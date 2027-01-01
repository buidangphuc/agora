## Why

The three apps show one refund in different places with different words. A return in cash has a state under the claim, a return paid online has it in another block, a goodwill refund is a "return request" on a cash order and a refund line on an online one, and a cancel says nothing about money. The apps compute amounts, deadlines and rights themselves, and when a read fails they say "Chưa có yêu cầu trả hàng" and offer a new one.
A seller has no inbox. Staff have a page for returns and another for transfers, and refused refunds can only be found with SQL.

initiative: money-flows

## What Changes

- Buyer, seller and staff see one list of everything that takes back an order, with one card for a cancel, a return and a goodwill refund, online or in cash. Stage, words, amounts, deadline and buttons come from `ListOrderUndos`.
- The forms for a return, a cancel and a goodwill refund, and the confirmation of a refund, show the amounts of `QuoteUndo` and compute none.
- A rejection asks for its reason.
- A read that fails says "Chưa tải được", offers to try again and shows no button that depends on it.
- The seller app gets the page "Thông báo" with an unread count in its menu. The buyer app shows only the notices for a buyer.
- The admin app gets the area "Hoàn và trả" with the page "Việc cần xử lý": queues, counts, age and the button "Ghi sổ lại".
- The e2e suite reads notices by their code and gets the scenarios of the step.

## Capabilities

### New Capabilities
- `undo-screens`: the list, the forms and the failed read in the three apps, and the work page of staff.
- `seller-inbox`: the notices of the seller in the seller app.

### Modified Capabilities
- `seller-return-refund-ui`, `cash-refund-claims`, `ui-orders`, `order-lifecycle-ui`, `dispute-cases-ui`, `order-direct-refunds`, `goodwill-refunds`, `xu-refunds`, `cod-platform-share`: they read the list instead of own rules and joins.
- `admin-area-navigation`, `admin-finance-lookup-ui`, `order-staff-access`: the area, the quote in the form, the queue of returns, the page of an order.
- `ui-account`: the notices of the buyer.

## Impact

`apps/buyer`, `apps/seller`, `apps/admin`, `e2e`, `tools/seed`. `contracts/testdata/refusal-reasons.json` (the audience of one reason), `packages/web/ui` (the card). No service, no proto. The buyer app calls `payment` no more on the page of an order, and the seller app only for the settlement.

## Non-goals

- A form for a goodwill refund in the seller app. The server allows it and no plan asks for the form.
- Stages in the lists of orders.
- A live update of an open page, an unread count in the buyer app, preferences in the seller app.
- The other 100 texts of the apps for a failed read.
- Removing the older fields and texts (`feedback-removals`).

## Non-functional requirements

- The page of an order makes one read for its refunds, whatever their number.
- A quote is asked for at most once every 400 ms while a person types, and an answer that comes late never replaces a newer one.
- Every new view passes the axe check in its normal, failed and open-dialog state, and has no horizontal scroll at 375 px.
- A page works without `payment` and without `notification`.

## Data classification

personal data: amounts and reasons of the own orders, as today. The inbox shows the notices of the signed-in person only. The work page of staff shows order ids and codes, no name and no contact data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Refunds | Elevation of privilege: a person presses a button that an old page still shows | `order` checks each call; the app shows its refusal and reads the list again |
| Inbox of the seller | Information disclosure: a guest or a buyer without a shop opens it | The layout of the seller app asks for the session and the right of a seller, as for every page |
| Queues of staff | Elevation of privilege: a member opens a tab of another right | The page shows only the queues that `order` counted for the member; the server action checks `refund.decide` before a call |
| Address bar | Information disclosure: an id of a person in a URL | The filters hold a queue, a cursor and an order id |

## Rollout and rollback

Lanes buyer, seller and admin are built beside `order-tells-the-stage` and `notices-of-money` against the contract, after logistics step L3 is in `main`. They are released with them. The e2e lane runs after all of them on `dev`. A fault is fixed forward.

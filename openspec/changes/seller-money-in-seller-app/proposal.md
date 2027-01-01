## Why

A seller whose wallet is below zero sees a number and no cause. His ledger stops at 30 lines without saying so, so the line that opened the debt can be out of sight, and no line names its order. A paid payout shows neither its day nor its bank reference, and a failed one has no reason. The page of a cash order says "Đơn chưa được đối soát vào ví" for ever.
This is the seller app of step M8 "Seller's money" of `plans/money-flows/plan.md`. The contract, the words and the rules of the services are in `seller-money-contract`.

initiative: money-flows

## What Changes

- `/seller/wallet` shows a card while the balance is below zero: the debt, its day, its cause, a link to the order, and what happens next.
- The ledger goes through all lines with a cursor, 20 to a page, and links a line to its order.
- The payout history shows why a payout failed or was rejected, the day of the transfer and the bank reference.
- The card "Đối soát thanh toán" of an order shows its statement: the totals, the net, whether the money is still held, and each line. A cash order says what the seller received in cash.
- The inbox names the wallet in its description, and the links of the new notices open the wallet page.
- A read that fails says so. It never reads as "no debt" or "no lines".

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `ui-seller`: the card of an order, the ledger, the payout history, and a new requirement for the debt.

## Impact

Only `apps/seller/**`. No service, no proto, no shared word.

| File | Also changed by |
|---|---|
| `src/app/seller/wallet/page.tsx` and its tests | M7: one line and one sentence below "Đang giữ". M8 does not touch these lines |
| `src/lib/gateway/payment.ts` | M7: `heldForRulings` in the balance. M8 adds `debt` beside it |
| `src/app/seller/orders/[id]/page.tsx` | M6: the return card. M8 changes the import, the read and the card of the settlement |
| `README.md`, `FEATURES.yaml` | M6 and M7, each in text of their own |

## Non-goals

- A repayment in the app, and a bank account to pay to.
- A list of ended debts: the ledger and the notices tell them.
- Filters or a search in the ledger, and a cursor for the payout history, which the server sends whole.
- The line of M7 about a ruling. `seller-payout-holdback` "The wallet shows what can be paid out" stays as it is.
- The statement for the buyer.
- The e2e scenarios (`seller-money-e2e-and-removals`).
- The page of an order for a seller who only has a wrong booking of it: his wallet shows the lines.

## Non-functional requirements

- The wallet page makes four reads side by side, as today; the page of an order makes one read for its statement, with a limit of 2 s, beside the others.
- One failed read changes only its own card.
- The app adds, subtracts and compares no two amounts of the server. It may look at the sign of one amount, and turn it to write it.
- Every new view passes the axe check in its normal and failed state, and the page has no horizontal scroll at 375 px.

## Data classification

personal data: the seller's own amounts and orders, as today. New on the screen: the bank reference of his own payouts. His account number still does not reach the page. Nothing of this enters an address, a log or a toast.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Statement of an order | Information disclosure: a seller opens the order of another | The page reads the statement only after its ownership check. `payment` gives a seller only his own lines, names other sellers of the order to staff only, and answers NOT_FOUND to everybody who has nothing in it |
| Wallet | Information disclosure: a guest opens the page | Session and `listing.write` are asked before any read; the seller id comes from the session, never from the address |
| Address bar | Information disclosure: money data in a URL | It holds a page number and the cursor of the server, which is a position and no data |
| Trust in the figures | Repudiation: a failed read looks like "no debt", and the seller relies on it | A failed read has its own text and draws no amount |

## Rollout and rollback

Built beside the other lanes of the step against `seller-money-contract`, and merged at any time after it. It reaches `main` in the one PR of changes 1 to 8 and the e2e part of change 9. Released together with `payment` and `gateway`: `GetOrderStatement` is unknown to the older gateway, and the card would say that it could not be loaded. A fault is fixed forward.

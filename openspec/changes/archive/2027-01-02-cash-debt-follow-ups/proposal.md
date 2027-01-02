## Why

Step M7 (disputes) left three faults that the owner asked to fix on 2027-01-02. A seller who owes cash by a ruling reads that the money of an order "is no longer held" while his wallet still holds it. A buyer whose order was refunded without goods is offered "Yêu cầu trả hàng", beside the sentence that no return can be sent. And a cash debt stays open when its refused undo is corrected to no cash, with nobody able to end it.

initiative: money-flows

## What Changes

- The notice of a release and the statement of an order say that the hold of the order has ended, and point to the wallet for what is still held.
- While a claim without goods stands, the button of the buyer reads "Yêu cầu hoàn thêm tiền".
- `payment` ends the open cash debt in the transaction that books a corrected undo without cash.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `cash-debts`: a correction to no cash ends the debt.
- `undo-screens`: the name of the button follows what can be asked for.
- `ui-seller`: the statement speaks of the hold of the order only.

## Impact

`contexts/payment/payment` (store, settlement), `packages/web/contract` (labels, `undos.ts`), `apps/buyer`, `apps/seller`. No migration, no change of the contract, no new right.

## Non-goals

- A staff action that closes a cash debt. The owner chose the automatic way: no screen changes the parts of an undo, "Ghi sổ lại" sends the stored ones, and an ordinary debt is ended with "Đóng khoản tiền mặt".
- The padding of the refund card in `/admin/disputes` (UI wave 0).

## Non-functional requirements

- The debt and the undo are written in one transaction, under the lock of the seller.

## Data classification

None: no new personal data is stored, sent or logged.

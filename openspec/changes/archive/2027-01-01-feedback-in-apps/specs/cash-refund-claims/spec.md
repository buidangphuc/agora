## MODIFIED Requirements

### Requirement: The three apps show the cash and its next step

The returns tab of buyer and seller and the queues of staff SHALL show the stage of the cash in the words of the web contract. "Đã trả", "Đã nhận tiền" and "Đóng khoản tiền mặt" SHALL be offered exactly when the answer of `order` allows the act, each behind a confirmation; closing SHALL need a note. A refused or failed call SHALL show an error and keep the state of the server.

#### Scenario: Cash refund: Each reader gets one next step

- **WHEN** the returns tab of the seller, the one of the buyer and the staff queue are rendered for each of the five cash states
- **THEN** each shows its text, and the button only in the states above
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `offers to report the cash only while it is owed`, `apps/buyer/src/features/order/UndoSection.test.tsx` `offers to confirm the cash while it is open`, `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `offers to close the cash only while it is owed`

#### Scenario: Cash refund: A refused step shows the error

- **WHEN** the gateway answers the report, the confirmation or the close with `RETURN_STATUS_NOT_ALLOWED` or permission denied
- **THEN** the app shows the matching text without the words of the server, and the state is read again
- **VERIFIED BY**: `apps/seller/src/features/seller/returnActions.test.ts` `maps a refused cash report`, `apps/buyer/src/features/order/returns.actions.test.ts` `maps a refused cash confirmation`, `apps/admin/src/features/orders/actions.test.ts` `maps a refused cash close`

#### Scenario: Cash refund: The seller pays and the buyer confirms

- **WHEN** a buyer returns part of a cash-on-delivery order, the seller approves it, refunds it and clicks "Đã trả", and the buyer clicks "Đã nhận tiền"
- **THEN** both read "Đã xong" after a reload, and neither page has a button left for this return
- **VERIFIED BY**: `e2e/tests/e2e/features/order/cash_refund.feature` `Cash refund: The seller pays and the buyer confirms`

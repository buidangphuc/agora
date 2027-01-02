# seller-return-refund-ui Specification

## Purpose
Defines the storefront RMA flow once the faked refund is gone. The seller approves, rejects and refunds returns from
the order page and sees the refund the payment actually applied. The buyer follows the return's status. No page
claims money moved unless the payment says so.

## Requirements

### Requirement: The buyer follows a return without a refund control

The buyer's order page SHALL list the order's returns, refunds and cancel with their stage, read through the gateway with
`ListOrderUndos`, so they are still shown after a reload. For an approved return it SHALL show the deadline of the answer
in Vietnam time as the latest time at which the refund is decided. It SHALL offer no refund control. The storefront's faked
refund helper SHALL stay removed.

#### Scenario: The buyer sees the return status without a refund button

- **WHEN** the buyer requests a return on a paid order, the seller approves and refunds it, and the buyer reloads the
  order page's returns tab
- **THEN** the return reads `Đã chấp nhận hoàn` or a later stage
- **AND** the page has no `Hoàn tiền` button in any return state
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/return_refund_ui.feature` `The seller refunds an approved return and it reads refunded`

#### Scenario: Return endings: The buyer sees the refund date and the outside refund

- **WHEN** the buyer opens the returns tab with an `APPROVED` return whose deadline is 2026-12-26T03:00:00Z and a decided return with owed cash
- **THEN** the first shows the date 26/12/2026 with the time 10:00, the second reads `Chờ trả tiền mặt` and names the cash that the seller owes, and neither has a refund control
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `dates an approved return and names owed cash`

### Requirement: The seller acts on an order's returns from the order page

The seller's order page (`/seller/orders/{id}?tab=returns`) SHALL list the order's returns, refunds and cancel, read through the gateway
with `ListOrderUndos` (`undo-screens`). Each SHALL show its reason, its amounts, its stage and the sentence for the seller, and SHALL offer exactly the
actions that the answer allows: `Duyệt`, `Từ chối`, `Hoàn tiền`, `Đã trả` and `Nhập lại kho`, however the order was paid.

Every action that moves money or goods SHALL ask for a confirmation before any call. `Từ chối` SHALL keep its confirm button off until one of the reasons of `ReturnRejectReason` is chosen. `Duyệt` and `Hoàn tiền` SHALL ask with the amounts of
`QuoteUndo`, and the shipping fee when it is part of them, and SHALL keep the confirm button off until the quote is there. When the seller owes the money in cash, that confirmation SHALL name the cash, say that Agora does not transfer it, and name the xu and the voucher part that Agora takes from the wallet beside it. When the claim gives neither money nor xu, that confirmation SHALL say why in the words of the card in place of the amount, and SHALL keep the sentence of the platform voucher when it is above 0. Once the refund is booked, the row SHALL say what the wallet paid, however the order was paid.

The time at which the system decides SHALL be the deadline of the answer, shown in Vietnam time. The page SHALL compute no date of its own.

Before `Duyệt` the row SHALL name the shipping fee when it is part of the amount.

`Nhập lại kho` SHALL ask for the number of units of each line that can be sold again, SHALL suggest none, and SHALL be sent only when every line has one.

Each action SHALL call only `DecideReturn`, `ReportCashPaid` or `RecordGoodsBack` through the gateway. The storefront SHALL NOT call `CreateGoodwillRefund`
for a return, and no storefront code SHALL report a refund as done without a gateway call. When an action fails, the
page SHALL show the error and the stage as the gateway reports it. The dialog of `Duyệt`, `Từ chối`, `Hoàn tiền`, `Đã trả` or
`Nhập lại kho` SHALL close only on success: on a failure it SHALL stay open with its input and show the error inside.
No error toast SHALL appear. A call
that throws, and a gateway call that brings no answer, is a failure with "Chưa nhận được kết quả. Vui lòng thử lại.". A known reason of `order` comes first.

#### Scenario: The seller approves a return from the order page

- **WHEN** the seller opens the returns tab of an order with a `PENDING` return and clicks `Duyệt` and confirms
- **THEN** the return reads `Đã duyệt` and offers `Hoàn tiền` and `Từ chối`
- **AND** a reload shows the same
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/return_refund_ui.feature` `The seller refunds an approved return and it reads refunded`

#### Scenario: The seller refunds an approved return and it reads refunded

- **WHEN** the seller clicks `Hoàn tiền` on an `APPROVED` return of 200000 on a credited paid order of 500000 and
  confirms
- **THEN** the return reads `Đã chấp nhận hoàn` or a later stage with no action left
- **AND** within the settle window `GetPayment` for the order through the gateway reads a refunded amount of 200000
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/return_refund_ui.feature` `The seller refunds an approved return and it reads refunded`

#### Scenario: The seller rejects a pending return

- **WHEN** the seller clicks `Từ chối` on a `PENDING` return, chooses a reason and confirms
- **THEN** the return reads `Đã từ chối` with the reason and no action left
- **AND** the payment's refunded amount is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestDecideReturnRejectedStaysTerminal`

#### Scenario: A COD return shows that its refund is handled outside the system

- **WHEN** the seller opens the returns tab of a cash-on-delivery order, never paid online, whose return is `APPROVED`, clicks `Hoàn tiền` and confirms
- **THEN** the confirmation of 82396 names 75.290đ in cash, the platform voucher of 10.377đ and 17.483đ as what leaves the wallet; the return reads `Chờ trả tiền mặt` and offers `Đã trả`, and reads "Ví đã trừ 17.483đ." when it is booked
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `refunds a cash return after a confirmation that names the cash`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `says what leaves the wallet of a cash refund`, `apps/seller/src/features/seller/returnActions.test.ts` `calls decideReturn only, then revalidates`

#### Scenario: Refunding a return that is no longer approved shows the error

- **WHEN** the seller has the returns tab open on an `APPROVED` return, the return is rejected through the gateway
  meanwhile, and the seller clicks `Hoàn tiền` and confirms
- **THEN** the page shows an error
- **AND** after a reload the return reads `Đã từ chối`, with no refund on the payment
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Return endings: The seller sees when the system refunds an approved return

- **WHEN** the seller opens the returns tab with an `APPROVED` return whose deadline is 2026-12-26T03:00:00Z, and one without a deadline
- **THEN** the first shows the date 26/12/2026 with the time 10:00 and the second shows no date
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `shows the automatic refund date of an approved return`

#### Scenario: Return endings: A rejection without a reason is not sent

- **WHEN** the seller confirms `Từ chối` without a reason, and then with "hàng đã qua sử dụng"
- **THEN** the confirm button is off and makes no call for the first, and the second sends GOODS_USED once
- **VERIFIED BY**: `apps/seller/src/features/seller/RejectReturnDialog.test.tsx` `needs a reason`, `apps/seller/src/features/seller/returnActions.test.ts` `sends the reason of a rejection`

#### Scenario: Goods back: The seller says what can be sold again

- **WHEN** the seller opens `Nhập lại kho` for a return of two lines, types 1 into one line, then 0 into the other, and confirms twice
- **THEN** the button is off until both lines have a number, one call with both numbers is made, the page is read again and the row reads what `order` answers about the stock
- **VERIFIED BY**: `apps/seller/src/features/seller/GoodsBackDialog.test.tsx` `asks for every line and sends once`

#### Scenario: Goods back: Nothing can be sold again

- **WHEN** the seller chooses "Không có sản phẩm nào bán lại được" and confirms, and in another case the call is refused because he answered before
- **THEN** the first sends 0 for every line, the second shows the text of GOODS_BACK_RECORDED and the row as the gateway reports it
- **VERIFIED BY**: `apps/seller/src/features/seller/GoodsBackDialog.test.tsx` `sends nothing for sale and shows a refusal`

#### Scenario: Goods back: A cut connection is not a refusal

- **WHEN** `RecordGoodsBack` fails with a code that does not prove that nothing arrived, such as ABORTED, INTERNAL or CANCELLED
- **THEN** the seller reads "Chưa nhận được kết quả. Vui lòng thử lại."
- **VERIFIED BY**: `apps/seller/src/features/seller/returnActions.test.ts` `says what happened`

#### Scenario: Return lines: A claim worth nothing promises the seller no money

- **WHEN** the seller opens the confirmation of a claim with 0 money and 0 xu, online and in cash, with and without a platform voucher
- **THEN** it says that vouchers paid the goods or that the value is in another refund, names no amount of 0, and keeps the voucher sentence when it is above 0
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `says that a claim worth nothing gives no money`

#### Scenario: Goods back: Every action of the seller has a button

- **WHEN** the list is rendered with each action that `order` can offer a seller, in every stage of a decided return
- **THEN** each has one button, and a claim without goods and a goodwill refund never have `Nhập lại kho`
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `every offered action has a button`

#### Scenario: A refused action keeps its dialog

- **WHEN** `Duyệt`, `Từ chối`, `Hoàn tiền` or `Đã trả` is refused
- **THEN** the dialog stays open with its input and shows the error inside, and no error toast appears; a success closes it
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `keeps the refund dialog open with the refusal inside`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `keeps the chosen reason of a rejection that was refused`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `reports the cash only after the confirmation, and shows a refusal`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `closes the dialog on success`

#### Scenario: A refused approval keeps its dialog

- **WHEN** `Duyệt` is refused, or a call brings no answer
- **THEN** the dialog stays open with the error inside and no toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `keeps the dialog of a refused approval with the refusal inside`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `reads a call that throws as a failure`

#### Scenario: An approval is confirmed with its amounts

- **WHEN** the seller clicks `Duyệt` on a `PENDING` return
- **THEN** nothing is sent until he confirms the dialog that shows what the buyer gets back
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `approves only after a confirmation with the quote`

#### Scenario: A return action without an answer

- **WHEN** the gateway call of `Duyệt`, `Từ chối`, `Hoàn tiền` or `Đã trả` brings no answer
- **THEN** the seller reads "Chưa nhận được kết quả. Vui lòng thử lại.", and a known reason of `order` shows its own text instead
- **VERIFIED BY**: `apps/seller/src/features/seller/returnActions.test.ts` `says that no result came: %s`, `apps/seller/src/features/seller/returnActions.test.ts` `reads a known reason first`

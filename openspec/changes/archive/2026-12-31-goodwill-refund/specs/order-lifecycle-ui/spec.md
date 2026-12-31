## MODIFIED Requirements

### Requirement: Returns follow the return window

The buyer SHALL be offered "Yêu cầu trả hàng" for a SHIPPED order and for a COMPLETED order while `now < return_window_ends_at`, and SHALL NOT be offered it for a PAID order or from the instant `return_window_ends_at` is reached. A COMPLETED order with a window SHALL show "Có thể trả hàng đến <date>" while open and "Đã hết thời hạn trả hàng" after. A goodwill refund, of a cash order or of an order paid online, SHALL NOT take the offer away: the form starts at and allows no more than the order value less the order's `direct_refunded_amount`, with no offer when nothing is left. A cash order also lists a return row of kind `REFUND_ONLY` for it, and the offer is made again below those rows. A server refusal with `ErrorInfo.reason` `RETURN_WINDOW_CLOSED` of domain `order` SHALL be shown as a fixed Vietnamese message.

#### Scenario: Order lifecycle: a return is offered for shipped orders and inside the window
- **WHEN** `canReturn` is evaluated for a SHIPPED order and for a COMPLETED order whose `return_window_ends_at` is one day after now
- **THEN** it is true for both and the detail shows "Yêu cầu trả hàng" and, for the completed one, "Có thể trả hàng đến"
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `return offered when shipped or inside the window`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `return action and window text inside the window`

#### Scenario: Order lifecycle: a return is not offered on a paid order
- **WHEN** `canReturn` is evaluated for PAID, PENDING and CANCELLED orders
- **THEN** it is false for all three
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `no return before shipping`

#### Scenario: Order lifecycle: the return window closes at its end instant
- **WHEN** `canReturn` is evaluated for a COMPLETED order at 1 ms before `return_window_ends_at` and at exactly `return_window_ends_at`
- **THEN** it is true then false, and the detail at the second instant shows "Đã hết thời hạn trả hàng" and no "Yêu cầu trả hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `return window closes at its end instant`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `window closed text replaces the return action`

#### Scenario: Order lifecycle: a completed order without a window leaves the decision to the server
- **WHEN** `canReturn` is evaluated for a COMPLETED order with no `return_window_ends_at`
- **THEN** it is true and no "Có thể trả hàng đến" text is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `completed order without window is offered`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `completed order without window shows no return deadline`

#### Scenario: Order lifecycle: a window-closed refusal is explained
- **WHEN** `createReturnRequestAction` gets a refusal with `ErrorInfo.reason` `RETURN_WINDOW_CLOSED` of domain `order`
- **THEN** it returns the error "Đã hết thời hạn trả hàng (15 ngày kể từ khi đơn hoàn thành)." for `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN` and `REFUND_AMOUNT_INVALID` their own fixed Vietnamese texts, and for any other refusal the generic message
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `window closed refusal is explained`

#### Scenario: Order lifecycle: a return on an order that is not the buyer's is refused
- **WHEN** `createReturnRequestAction` for an order that is not the owner's gets `PERMISSION_DENIED` (403) from the server
- **THEN** it returns `{ ok: false }` with the generic message and the returns list is not revalidated
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `foreign order return is refused`

#### Scenario: Order lifecycle: a return is accepted on a shipped order
- **WHEN** a buyer opens the detail of a SHIPPED order and submits a return with a reason
- **THEN** the modal closes and the returns tab shows a "Chờ duyệt" badge, and `ListOrderReturns` returns one PENDING return
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`

#### Scenario: Order lifecycle: after the return window no return is offered
- **WHEN** the stack runs with the short return window of the lifecycle overlay and a buyer opens a completed order after that window
- **THEN** the detail shows "Đã hết thời hạn trả hàng" and no "Yêu cầu trả hàng", and a `CreateReturnRequest` for it through the gateway is refused with `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_window_test.go` `TestCreateReturnRequestWindowClosedIsFailedPrecondition`

#### Scenario: Order lifecycle: a goodwill refund keeps the return request
- **WHEN** orders of 50000 inside their window have 20000 or 50000 given back as goodwill refunds, on a cash order with a return row and on an order paid online without one
- **THEN** after 20000 "Yêu cầu trả hàng" is offered for 30000 in the header and in the returns tab, and after 50000 nothing is offered
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `still offers a return for what a goodwill refund left`; `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `offers no return when a goodwill refund left nothing`; `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `offers a return below goodwill refunds, limited to what is left`; `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `limits an online order to what a goodwill refund left without a row`; `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `offers no return on an online order given back in full`; `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `limits an online order to what a goodwill refund left without a row`; `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `offers no return on an online order given back in full`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers no return on a shipped order given back in full`

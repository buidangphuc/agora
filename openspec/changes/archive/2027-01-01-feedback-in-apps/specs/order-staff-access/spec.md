## MODIFIED Requirements

### Requirement: Staff work through a queue of returns

`ListReturnsForStaff` SHALL need `return.view` and return returns oldest first with the filters order id, buyer id, seller id and statuses, paged like the orders. A row SHALL hold the return as `ListOrderUndos` gives it to staff, with its stage, its parts and the allowed actions. The page "Yêu cầu trả hàng" SHALL draw them as they are, with a tab for every status, closed ones included. The rows of one page SHALL be completed with a fixed number of queries.

#### Scenario: Return queue: Oldest first with its parts
- **WHEN** 25 returns of paid and of cash orders are read page by page with the status requested
- **THEN** every one appears once, oldest first, with the same stage, parts and actions as `ListOrderUndos`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/staff_lists_pg_test.go` `TestStaffReturnsArePagedOldestFirst`; `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestAQueueRowEqualsTheReturnOfTheOrder`

#### Scenario: Return queue: A fixed number of queries
- **WHEN** a page of 1 and a page of 20 returns are read
- **THEN** both make the same number of store calls
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestAPageOfReturnsNeedsAFixedNumberOfReads`

#### Scenario: Return queue: Refused
- **WHEN** a member with `order.view` alone reads the queue, and a member with `return.view` sends an unknown cursor and an unknown status
- **THEN** the first call fails with `PERMISSION_DENIED` and the others with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestTheStaffListsRefuseBadFilters`; `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`

#### Scenario: Return queue: The page draws what the row allows
- **WHEN** the queue shows a return in every stage to a member with and one without `return.decide`
- **THEN** each row has the badge and the sentence for staff, the first member gets a button for exactly the allowed actions, the second none
- **VERIFIED BY**: `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `draws what the row allows`

### Requirement: The order team works in the admin app

The admin app SHALL offer `/admin/orders` with `order.view`, `/admin/orders/<id>` with `order.view`, `/admin/returns` with `return.view` and `/admin/cod-flags` with `cod_flag.view`. The page of an order SHALL show status, amounts, payment method and times, the goodwill refunds, the tracking code and the time of delivery when the order has them, steps, address and, only with `return.view` or `refund.view`, every return, refund and cancel of the order with its stage (`undo-screens`). The state of a SHIPPED order with a time of delivery SHALL read "Đã giao". A button SHALL be drawn only with the permission of its call and only for a state in which the call can work. The hand-over SHALL be one button without fields. The app SHALL NOT offer to complete an order. A forced cancel SHALL be offered for PENDING and PAID, and for a SHIPPED order only when it has no time of delivery and was handed over more than 14 days ago. With `payment.refund` the page SHALL offer a goodwill refund (`admin-finance-lookup-ui`) exactly when `QuoteUndo` accepts one for the order, and SHALL NOT decide it from status, paid time or delivery. A forced cancel and every decision about a return SHALL ask for a confirmation. `/admin/cases?tab=cod` SHALL lead to `/admin/cod-flags`.

#### Scenario: Order team: From an unknown order to a decided return
- **WHEN** the owner creates a group with `order.view`, `order.edit`, `return.view` and `return.decide` and a member of it, and the member filters the list by the seller, opens the order, ships it, and approves a waiting return in the queue
- **THEN** the pages show the new states, and the audit log names the member for the opened order, the shipment and the return
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/order_team.feature` `Order team: From an unknown order to a decided return`

#### Scenario: Order team: Closed doors
- **WHEN** the same member opens the vouchers, and calls `DeactivateVoucher`, `ForceFailSaga` and `ResolveSellerCodFlag` with the token
- **THEN** the page shows "Không có quyền", and the three calls answer HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/order_team.feature` `Order team: Closed doors`

#### Scenario: Order page: Read only
- **WHEN** a member with `order.view` alone opens an order that can be shipped
- **THEN** the page shows no button and does not ask for the returns
- **VERIFIED BY**: `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `shows no action and no returns with order.view alone`

#### Scenario: Order page: Cancelled with a release that waits
- **WHEN** a forced cancel answers without success because the stock is released later
- **THEN** the page says that the order is cancelled and the stock follows
- **VERIFIED BY**: `apps/admin/src/features/orders/actions.test.ts` `reports a cancelled order whose stock release waits`

#### Scenario: Return queue: Cash or online
- **WHEN** the queue shows an approved return of a paid order and one of a cash order, and a decided cash return in each state of its cash
- **THEN** both approved returns offer to reject and to refund, and a decided cash return offers "Đóng khoản tiền mặt" only while the cash is owed
- **VERIFIED BY**: `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `offers the ending that fits the payment`, `offers to close the cash only while it is owed`

#### Scenario: COD flags: The old address
- **WHEN** `/admin/cases?tab=cod` is opened
- **THEN** the browser lands on `/admin/cod-flags`
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `leads every old cases link to its page`

#### Scenario: Order page: A goodwill refund of a cash order
- **WHEN** a member with `order.view` and `payment.refund` opens a delivered cash order, a shipped cash order on the road and then delivered, a paid order and a cancelled one, and a member without `payment.refund` opens the first
- **THEN** the quote is accepted for the delivered cash orders and the paid order and the form is offered there only, not on the order on the road or the cancelled one, and for the second member neither quote nor form exists
- **VERIFIED BY**: `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `offers a goodwill refund as the quote answers`, `contexts/ordering/order/internal/store/parcel_test.go` `TestACashGoodwillNeedsADelivery`

#### Scenario: Order page: The claim of a goodwill refund is followed
- **WHEN** a member with `return.view` opens a cash order with a goodwill refund whose cash the seller owes
- **THEN** its card reads "Hoàn tiền thiện chí" and says that the seller has not paid, and the amounts of the order name the sum of the accepted goodwill refunds
- **VERIFIED BY**: `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `names the goodwill refunds and their sum`

#### Scenario: Order page: One button hands an order over
- **WHEN** a member with `order.edit` presses the hand-over button of an order, twice in a row
- **THEN** one call `UpdateOrderStatus` sets SHIPPED without a code, the page names the tracking code of the answer and offers no completion
- **VERIFIED BY**: `apps/admin/src/features/orders/OrderControls.test.tsx` `hands over with one button and no field`, `two clicks hand over once`, `offers no completion`; `apps/admin/src/lib/gateway/orders.test.ts` `hands over through UpdateOrderStatus without a code`

#### Scenario: Order page: The code and the time of delivery
- **WHEN** a member opens a delivered order with a tracking code
- **THEN** the page reads "Đã giao" and shows the code and the time of delivery, and no shipment is read
- **VERIFIED BY**: `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `shows the code and the time of delivery`, `reads Đã giao after delivery`, `reads no shipment`

#### Scenario: Order page: A shipped order that hangs
- **WHEN** the page rules see a shipped order handed over 13 days ago, 15 days ago, 15 days ago and delivered, and one without a time of hand-over
- **THEN** only the order handed over 15 days ago and not delivered can be force cancelled
- **VERIFIED BY**: `apps/admin/src/features/orders/domain/orderRules.test.ts` `a shipped order can be force cancelled only when it hangs`

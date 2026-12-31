## MODIFIED Requirements

### Requirement: Each order RPC asks for its own staff permission

A principal of type user SHALL reach an order that is not its own only with the permission of the call: `GetOrder`, `GetShipmentTracking` and `GetSagaState` with `order.view`; `UpdateOrderStatus` and `CreateShipment` with `order.edit`; `ForceFailSaga` with `order.force_cancel`; `GetReturnRequest` and `ListOrderReturns` with `return.view`; `DecideReturn` and `CloseCashClaim` with `return.decide`; `ListSellerCodFlags` with `cod_flag.view`; `ResolveSellerCodFlag` with `cod_flag.decide`. The scopes `admin` and `order.admin` SHALL open none of them. A permission in the token of a service SHALL count for nothing. The access of the buyer, the seller and a service with `order.read` SHALL stay as it is.

#### Scenario: Order rights: One permission opens its calls only
- **WHEN** every RPC above is called on a foreign order by a visitor, a stranger, a caller with `admin` and `order.admin`, a service with all seven names, and by seven members with one permission each
- **THEN** exactly the calls of the held permission succeed, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`

#### Scenario: Order rights: Buyer and seller
- **WHEN** the buyer and the seller of an order without any permission make the calls they may make today
- **THEN** the answers are unchanged and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestTheOwnersOfAnOrderNeedNoPermission`

#### Scenario: Order rights: The owner of the marketplace
- **WHEN** a token with the whole catalogue makes each call
- **THEN** each succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestTheOwnerOfTheMarketplaceMayDoAll`

#### Scenario: Order rights: The cash steps of the parties are not open to staff
- **WHEN** a member with every order permission calls `ReportCashPaid` and `ConfirmCashReceived` on a foreign return
- **THEN** both calls fail with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestNobodyMovesTheCashOfSomebodyElse`

### Requirement: Staff work through a queue of returns

`ListReturnsForStaff` SHALL need `return.view` and return returns oldest first with the filters order id, buyer id, seller id and statuses, paged like the orders. A row SHALL hold the return as `ListOrderReturns` gives it, with its parts, and whether the order was paid online, because that tells how the money goes back. The rows of one page SHALL be completed with a fixed number of queries.

#### Scenario: Return queue: Oldest first with its parts
- **WHEN** 25 returns of paid and of cash orders are read page by page with the status requested
- **THEN** every one appears once, oldest first, with the same parts and `can_escalate` as `ListOrderReturns`, and with `paid_online`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/staff_lists_pg_test.go` `TestStaffReturnsArePagedOldestFirst`; `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestAQueueRowEqualsTheReturnOfTheOrder`

#### Scenario: Return queue: A fixed number of queries
- **WHEN** a page of 1 and a page of 20 returns are read
- **THEN** both make the same number of store calls
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestAPageOfReturnsNeedsAFixedNumberOfReads`

#### Scenario: Return queue: Refused
- **WHEN** a member with `order.view` alone reads the queue, and a member with `return.view` sends an unknown cursor and an unknown status
- **THEN** the first call fails with `PERMISSION_DENIED` and the others with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestTheStaffListsRefuseBadFilters`; `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`

### Requirement: The order team works in the admin app

The admin app SHALL offer `/admin/orders` with `order.view`, `/admin/orders/<id>` with `order.view`, `/admin/returns` with `return.view` and `/admin/cod-flags` with `cod_flag.view`. The page of an order SHALL show status, amounts, payment method and times, what was refunded directly, shipment, steps, address and, only with `return.view`, its returns. A button SHALL be drawn only with the permission of its call and only for a state in which the call can work. A forced cancel and every decision about a return SHALL ask for a confirmation. `/admin/cases?tab=cod` SHALL lead to `/admin/cod-flags`.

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

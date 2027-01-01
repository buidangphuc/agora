# order-staff-access Specification

## Purpose
Who of the staff reads and changes the orders, returns and cash-on-delivery flags of others, and the lists they work with.

## Requirements

### Requirement: Each order RPC asks for its own staff permission

A principal of type user SHALL reach an order that is not its own only with the permission of the call: `GetOrder` and `GetSagaState` with `order.view`; `UpdateOrderStatus` with `order.edit`; `ForceFailSaga` with `order.force_cancel`; `GetReturnRequest` with `return.view`; `ListOrderUndos` with `return.view`, `refund.view` or `dispute.view`; `QuoteUndo` and `ListUndoWork` with the permission of the case and of the queue (`undo-stages`); `DecideReturn` and `CloseCashClaim` with `return.decide`; `CloseDisputeHold` with `dispute.decide`; `CreateGoodwillRefund` with `payment.refund`; `ListSellerCodFlags` with `cod_flag.view`; `ResolveSellerCodFlag` with `cod_flag.decide`. The scopes `admin` and `order.admin` SHALL open none of them. A permission in the token of a service SHALL count for nothing. The buyer and the seller SHALL need no permission for their own order. A service with `order.read` SHALL reach `GetOrder` and no other call of this list; `GetReturnRequest` SHALL refuse it.

#### Scenario: Order rights: One permission opens its calls only
- **WHEN** every RPC above is called on a foreign order by a visitor, a stranger, a caller with `admin` and `order.admin`, a service with the names of all these permissions, and by one member for each permission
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

#### Scenario: Order rights: The dispute team reads the order it rules on

- **WHEN** a member with `dispute.view` alone lists the undos of a foreign order and then calls `GetReturnRequest`, `GetOrder` and `CloseDisputeHold`, and a member with `dispute.decide` alone closes a hold that can be closed and lists the undos
- **THEN** the list and the close succeed, and every other call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`

#### Scenario: Order rights: A service reads the order and not the return
- **WHEN** a service with `order.read` calls `GetOrder`, and then `GetReturnRequest` for a return of this order
- **THEN** the first succeeds and the second gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_return_read_test.go` `TestGetReturnRequestServicePrincipalDenied`

### Requirement: Staff changes and opened orders are audited first

Each change that a caller makes while holding the permission of the call SHALL be audited as today, also when the caller is the seller. `GetOrder` SHALL write `order.staff_view` on the order, without metadata, before it answers a user who is neither its buyer nor its seller. IF the audit write fails, THEN the call SHALL be `UNAVAILABLE`, answer no data and change nothing. Reads by the buyer, the seller and a service SHALL never call `audit`.

#### Scenario: Order audit: Every staff change writes its entry
- **WHEN** a member with the permission of the call makes each of the five changes, and then again while `audit` is down
- **THEN** the first round writes one entry per call with its action and target, and the second is `UNAVAILABLE` with nothing changed
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEveryStaffChangeIsAuditedFirst`

#### Scenario: Order audit: An opened order
- **WHEN** a member with `order.view` opens an order, then its buyer, its seller and a service with `order.read`
- **THEN** one entry `order.staff_view` names the member and the order, without contact data
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestAnOpenedOrderIsAudited`

#### Scenario: Order audit: An order is not opened without the entry
- **WHEN** `audit` is down and a member and the buyer open the order
- **THEN** the member gets `UNAVAILABLE` and the buyer the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestAnOrderIsNotOpenedWithoutAudit`

### Requirement: Staff find orders without knowing them

`ListOrdersForStaff` SHALL need `order.view` and return orders newest first, 20 by default and 100 at most, with the filters order id, buyer id, seller id, statuses and time of creation from (inclusive) and to (exclusive), all combined with AND. A row SHALL hold ids, status, amounts, payment method, times and the number of items, and SHALL NOT hold a name, phone, address or product title. The total SHALL be -1. An unknown cursor, an unknown status and a period that ends before it starts SHALL be `INVALID_ARGUMENT`.

#### Scenario: Order list: Filters and pages
- **WHEN** 45 orders of three sellers with equal times of creation are read page by page, and then with each filter and with two together
- **THEN** every order appears once, newest first, and each filter returns exactly its orders
- **VERIFIED BY**: `contexts/ordering/order/internal/store/staff_lists_pg_test.go` `TestStaffOrdersArePagedAndFiltered`

#### Scenario: Order list: No contact data
- **WHEN** a member lists an order with an address
- **THEN** no field of the answer holds the name, the phone, the address or a title
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestTheOrderListHoldsNoContactData`

#### Scenario: Order list: Refused input
- **WHEN** the list gets an unknown cursor, an unknown status and a reversed period
- **THEN** each is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_lists_test.go` `TestTheStaffListsRefuseBadFilters`

#### Scenario: Order list: The plan of the query
- **WHEN** both lists are explained on 20,000 rows without a filter, by status, by buyer and by seller
- **THEN** no plan holds a sequential scan of `orders` or `order_returns`, and none sorts more than one buyer's or seller's rows
- **VERIFIED BY**: `contexts/ordering/order/internal/store/staff_lists_pg_test.go` `TestTheStaffListsUseAnIndex`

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

### Requirement: The delivery details of an order have their own call

`OrderService` SHALL define `GetDeliveryDetails`, which answers the name, phone and street of the recipient, the ward and province, whether the buyer is erased, and the items of the parcel. The items SHALL carry no price.

#### Scenario: Delivery details: The call has fixed names and numbers

- **WHEN** the descriptor test reads `OrderService.GetDeliveryDetails` and its messages
- **THEN** the request holds the order id, the response holds `recipient_name`, `phone`, `street`, `ward_name`, `province`, `erased` and `items` with the numbers 1 to 7
- **VERIFIED BY**: `contracts/platform/order/v1/delivery_details_contract_test.go` `TestDeliveryDetailsHaveFixedNamesAndNumbers`

#### Scenario: Delivery details: An item carries no price

- **WHEN** the descriptor test reads `DeliveryItem`
- **THEN** it holds the title, the variant name and the quantity, and does not hold a price or any other field
- **VERIFIED BY**: `contracts/platform/order/v1/delivery_details_contract_test.go` `TestDeliveryItemsCarryNoPrice`

### Requirement: A refused address has a fixed reason

`order` SHALL refuse the delivery details of an order that was not handed over with `FailedPrecondition` and the reason `ORDER_NOT_HANDED_OVER`. No app shows it from the refusal table.

#### Scenario: Delivery details: An order that was not handed over has a fixed reason

- **WHEN** `order` refuses with `ErrNotHandedOver`
- **THEN** the status is `FailedPrecondition` with the reason `ORDER_NOT_HANDED_OVER` of the domain `order`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_refusal_test.go` `TestAnOrderThatWasNotHandedOverHasItsReason`

### Requirement: The edge gates the delivery details

The gateway SHALL forward `GetDeliveryDetails` only for a user with `shipment.view` and SHALL treat it as a read.

#### Scenario: Delivery details: Only shipment.view passes the edge

- **WHEN** holders of one permission each, a seller, a token with the old admin scopes and a visitor call `GetDeliveryDetails` through the gateway
- **THEN** only the holder of `shipment.view` reaches `order`, a visitor gets HTTP 401 and all others HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/order_staff_policy_test.go` `TestOrderProceduresNeedTheirPermission`

#### Scenario: Delivery details: The edge repeats the read when order is down

- **WHEN** `order` answers `UNAVAILABLE` to `GetDeliveryDetails`
- **THEN** the gateway calls it again, as for other reads
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: An address is read by shipment staff while the order is on its way

`order` SHALL answer the delivery details only to a user with `shipment.view`, only while the order is SHIPPED, and only after `order.delivery_view` is audited. It SHALL know an erased buyer from the stored address and not from the name.

#### Scenario: Delivery details: Shipment staff read the address of a shipped order

- **WHEN** staff with shipment.view ask for the delivery details of a SHIPPED order
- **THEN** they read the recipient, phone, street, ward, province and the items, after order.delivery_view was written with the order id only
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestStaffWhoSeeShipmentsReadTheDeliveryDetails`

#### Scenario: Delivery details: Nobody else reads an address

- **WHEN** a visitor, the buyer, the seller, staff without shipment.view or a service asks
- **THEN** the call is refused with Unauthenticated for a visitor and PermissionDenied for the others, and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestNobodyElseReadsTheDeliveryDetails`

#### Scenario: Delivery details: An address is readable only while the order is shipped

- **WHEN** staff ask for an order that is pending, paid, completed or cancelled
- **THEN** the call is refused with ORDER_NOT_HANDED_OVER and no address
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestDeliveryDetailsOnlyWhileTheOrderIsShipped`

#### Scenario: Delivery details: No address without an audit row

- **WHEN** the audit write fails
- **THEN** the call is Unavailable and answers no address
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestNoAddressWhenTheAuditIsDown`

#### Scenario: Delivery details: An erased buyer is known by the stored address

- **WHEN** the buyer deleted the account, or another buyer typed the mask as name and street
- **THEN** only the erased one answers erased with empty texts and the items
- **VERIFIED BY**: `contexts/ordering/order/internal/store/delivery_details_test.go` `TestAnErasedBuyerIsKnownByTheStoredAddress`, `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestAnErasedBuyerHasNoDeliveryText`

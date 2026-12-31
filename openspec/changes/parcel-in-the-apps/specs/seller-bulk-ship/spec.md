## REMOVED Requirements

### Requirement: Bulk ship moves each selected order to SHIPPED and reports per-order results

**Reason**: no code is typed any more, so its scenarios about typed and duplicate codes cannot happen.

**Migration**: "Bulk ship hands each selected order over and reports per-order results".

## ADDED Requirements

### Requirement: Bulk ship hands each selected order over and reports per-order results

Confirming "Gửi hàng loạt" SHALL call `OrderService.UpdateOrderStatus` once per selected order with status SHIPPED and no tracking number, with at most 4 calls in flight. No code is typed: the dialog SHALL list the chosen orders and `order` SHALL make each tracking code. The result list SHALL show one row per order with success or a fixed Vietnamese reason: the text of the `order` refusal reason when it has one, except `ORDER_STATUS_NOT_ALLOWED`, else the text of the Connect code. A failure of one order SHALL NOT stop or roll back the others. Orders that succeeded SHALL leave the selection; failed orders SHALL stay selected. The action SHALL stop starting new calls 15 s after the batch began and report each unstarted order as not attempted.

#### Scenario: Bulk ship: three paid orders ship
- **WHEN** the seller selects 3 PAID orders and confirms
- **THEN** `UpdateOrderStatus` is called 3 times with status SHIPPED and no tracking number and the result list shows 3 successes
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `ships each order without a code`

#### Scenario: Bulk ship: the dialog lists the orders and has no field
- **WHEN** the seller opens "Gửi hàng loạt" with an order selected
- **THEN** the dialog lists the order with its recipient and has no field
- **VERIFIED BY**: `apps/seller/src/features/seller/BulkShipModal.test.tsx` `lists the chosen orders and has no field`

#### Scenario: Bulk ship: one order cancelled meanwhile fails only its row
- **WHEN** 3 orders are confirmed and `UpdateOrderStatus` answers FAILED_PRECONDITION for the second
- **THEN** the result list shows rows 1 and 3 as success and row 2 as "Trạng thái đơn không cho phép gửi (có thể đã huỷ hoặc đã gửi)", and the other two calls still happened
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `one failure does not stop the others`

#### Scenario: Bulk ship: another seller's order is denied per row
- **WHEN** the input contains an order of another seller and `UpdateOrderStatus` answers PERMISSION_DENIED for it
- **THEN** that row shows "Không có quyền với đơn này", no other row is affected, and no upstream error text is shown
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `foreign order is denied per row`

#### Scenario: Bulk ship: at most four calls are in flight
- **WHEN** 50 orders are confirmed and each `UpdateOrderStatus` takes 100 ms
- **THEN** the observed maximum of concurrent calls is 4 and all 50 results come back in input order
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/bulkShip.test.ts` `runner caps concurrency at 4 and keeps order`

#### Scenario: Bulk ship: orders not started within 15 seconds are reported as not attempted
- **WHEN** the batch has run for 15 s with 10 orders not yet started
- **THEN** those 10 rows show "Chưa xử lý, hãy thử lại", no further call is started, and the 40 earlier rows keep their own results
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/bulkShip.test.ts` `deadline marks unstarted as not attempted`

#### Scenario: Bulk ship: failed rows stay selected and shipped rows leave
- **WHEN** a batch of 3 ends with row 2 failed
- **THEN** the selection holds only order 2 and the list is revalidated once
- **VERIFIED BY**: `apps/seller/src/features/seller/BulkShipModal.test.tsx` `failed rows stay selected`

#### Scenario: Bulk ship: a order outage fails rows with a reason
- **WHEN** `UpdateOrderStatus` answers UNAVAILABLE for every order of a batch of 2
- **THEN** both rows show "Dịch vụ đơn hàng đang bận" and the modal stays open with the retry option
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `unavailable maps to a busy reason`

#### Scenario: Bulk ship: an order without a known shop says what to do
- **WHEN** `UpdateOrderStatus` answers FAILED_PRECONDITION with the reason `SHIP_FROM_UNKNOWN` for an order
- **THEN** that row tells the seller to contact Agora
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `a row whose shop is not known says what to do`

## MODIFIED Requirements

### Requirement: The bulk ship action validates and authorises before any upstream call

`bulkShipOrdersAction` SHALL require a session principal with scope `listing.write` and SHALL accept a list of 1 to 50 distinct non-empty order ids and nothing else. Any violation SHALL return an error result and SHALL make no `UpdateOrderStatus` call. Duplicate ids SHALL be collapsed to one call. Ownership SHALL be decided only by `order`.

#### Scenario: Bulk ship: more than 50 ids are rejected before any call
- **WHEN** the action receives 51 distinct order ids
- **THEN** it returns an error "Chọn tối đa 50 đơn" and `UpdateOrderStatus` is never called
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `51 ids rejected without calls`

#### Scenario: Bulk ship: an empty batch is rejected
- **WHEN** the action receives an empty list
- **THEN** it returns an error and `UpdateOrderStatus` is never called
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `empty batch rejected`

#### Scenario: Bulk ship: duplicate ids ship once
- **WHEN** the action receives the same order id twice
- **THEN** `UpdateOrderStatus` is called once and the result list has one row for it
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `duplicate ids collapse`

#### Scenario: Bulk ship: a principal without listing.write is denied
- **WHEN** the action runs for an anonymous visitor, and again for a signed-in principal without `listing.write`
- **THEN** both get an error result and `UpdateOrderStatus` is never called
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `scope required before any call`

### Requirement: Bulk ship and batch print are verified in the browser against the real services

Bulk ship and batch print SHALL work against the real gateway and order: shipped orders SHALL show as "Đang giao hàng" after the batch and the batch print SHALL list the selected orders' buyers.

#### Scenario: Bulk ship: a seller ships several paid orders in the browser
- **WHEN** a seller with 3 PAID orders selects all three on `/seller/orders` and confirms without typing a code
- **THEN** the result list shows 3 successes and the three orders show status "Đang giao hàng" on the list, each with a tracking number on its detail page
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_bulk_ship.feature` `Bulk ship: a seller ships several paid orders in the browser`

#### Scenario: Bulk ship: an order cancelled meanwhile fails only its row in the browser
- **WHEN** a seller selects 3 PAID orders, one of them is cancelled by its buyer, and the seller confirms
- **THEN** the cancelled order's row shows its failure reason and the other two orders become "Đang giao hàng"
- **VERIFIED BY**: `apps/seller/src/features/order/actions.test.ts` `one failure does not stop the others`; `apps/seller/src/features/seller/BulkShipModal.test.tsx` `Bulk ship: failed rows stay selected and shipped rows leave: failed rows stay selected`; `contexts/ordering/order/internal/order/transitions_test.go` `TestUpdateOrderStatus_EveryPairForTheSeller`; `contexts/ordering/order/internal/rpc/errors_test.go` `TestHandlerMappedErrorsUseStableMessages`

#### Scenario: Bulk ship: batch print shows one slip per selected order in the browser
- **WHEN** a seller selects 2 orders and clicks "In phiếu hàng loạt"
- **THEN** the print page shows 2 packing slips with the two buyers' recipient names
- **VERIFIED BY**: `apps/seller/src/features/seller/BulkShipBar.test.tsx` `opens the batch print page for exactly the selected orders`

#### Scenario: Bulk ship: another seller cannot ship or print a foreign order in the browser
- **WHEN** seller B opens `/seller/orders/print?ids=` with an order id of seller A
- **THEN** the page shows no slip and names the order in the "Không in được" notice
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/print/page.test.tsx` `unreadable order named not printed`; `contexts/ordering/order/internal/rpc/errors_test.go` `TestGetOrderStrangerPermissionDenied`; `apps/seller/src/features/order/actions.test.ts` `foreign order is denied per row`; `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_UpdateOrderStatus_Authz`

## MODIFIED Requirements

### Requirement: Bulk ship and batch print are verified in the browser against the real services

Bulk ship and batch print SHALL work against the real gateway and order: shipped orders SHALL show as "Đang giao hàng" after the batch and the batch print SHALL list the selected orders' buyers.

#### Scenario: Bulk ship: a seller ships several paid orders in the browser
- **WHEN** a seller with 3 PAID orders selects all three on `/seller/orders`, enters a tracking number for one and confirms
- **THEN** the result list shows 3 successes and the three orders show status "Đang giao hàng" on the list, the one tracking number on its detail page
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

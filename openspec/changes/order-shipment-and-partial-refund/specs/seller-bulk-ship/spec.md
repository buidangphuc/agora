## MODIFIED Requirements

### Requirement: Bulk ship moves each selected order to SHIPPED and reports per-order results

Confirming "Gửi hàng loạt" SHALL call `OrderService.UpdateOrderStatus` once per selected order with status SHIPPED and the optional tracking number typed for that order (trimmed; omitted when empty), with at most 4 calls in flight. The result list SHALL show one row per order with success or a fixed Vietnamese reason mapped from the Connect code. A failure of one order SHALL NOT stop or roll back the others. Orders that succeeded SHALL leave the selection; failed orders SHALL stay selected. Neither the seller app nor team-order SHALL invent tracking numbers. A tracking number already used by another shipment SHALL fail only its own row. The action SHALL stop starting new calls 15 s after the batch began and report each unstarted order as not attempted.

#### Scenario: Bulk ship: three paid orders ship with tracking numbers
- **WHEN** the seller selects 3 PAID orders, types tracking numbers "T1" and "T2" for the first two and leaves the third empty, and confirms
- **THEN** `UpdateOrderStatus` is called 3 times with status SHIPPED and tracking "T1", "T2" and "" and the result list shows 3 successes
- **VERIFIED BY**: `team-frontend-seller/src/features/order/actions.test.ts` `bulk ship sends status and tracking per order`

#### Scenario: Bulk ship: one order cancelled meanwhile fails only its row
- **WHEN** 3 orders are confirmed and `UpdateOrderStatus` answers FAILED_PRECONDITION for the second
- **THEN** the result list shows rows 1 and 3 as success and row 2 as "Trạng thái đơn không cho phép gửi (có thể đã huỷ hoặc đã gửi)", and the other two calls still happened
- **VERIFIED BY**: `team-frontend-seller/src/features/order/actions.test.ts` `one failure does not stop the others`

#### Scenario: Bulk ship: another seller's order is denied per row
- **WHEN** the input contains an order of another seller and `UpdateOrderStatus` answers PERMISSION_DENIED for it
- **THEN** that row shows "Không có quyền với đơn này", no other row is affected, and no upstream error text is shown
- **VERIFIED BY**: `team-frontend-seller/src/features/order/actions.test.ts` `foreign order is denied per row`

#### Scenario: Bulk ship: at most four calls are in flight
- **WHEN** 50 orders are confirmed and each `UpdateOrderStatus` takes 100 ms
- **THEN** the observed maximum of concurrent calls is 4 and all 50 results come back in input order
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/domain/bulkShip.test.ts` `runner caps concurrency at 4 and keeps order`

#### Scenario: Bulk ship: orders not started within 15 seconds are reported as not attempted
- **WHEN** the batch has run for 15 s with 10 orders not yet started
- **THEN** those 10 rows show "Chưa xử lý, hãy thử lại", no further call is started, and the 40 earlier rows keep their own results
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/domain/bulkShip.test.ts` `deadline marks unstarted as not attempted`

#### Scenario: Bulk ship: failed rows stay selected and shipped rows leave
- **WHEN** a batch of 3 ends with row 2 failed
- **THEN** the selection holds only order 2 and the list is revalidated once
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/BulkShipModal.test.tsx` `failed rows stay selected`

#### Scenario: Bulk ship: a team-order outage fails rows with a reason
- **WHEN** `UpdateOrderStatus` answers UNAVAILABLE for every order of a batch of 2
- **THEN** both rows show "Dịch vụ đơn hàng đang bận" and the modal stays open with the retry option
- **VERIFIED BY**: `team-frontend-seller/src/features/order/actions.test.ts` `unavailable maps to a busy reason`

#### Scenario: Bulk ship: a tracking number already in use fails only its row
- **WHEN** `UpdateOrderStatus` answers ALREADY_EXISTS for one order of a batch
- **THEN** that row shows "Mã vận đơn đã được dùng cho đơn khác" and the other orders are shipped
- **VERIFIED BY**: `team-frontend-seller/src/features/order/actions.test.ts` `duplicate tracking number is explained per row`

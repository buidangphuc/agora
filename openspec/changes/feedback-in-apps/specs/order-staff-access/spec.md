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

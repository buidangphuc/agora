## ADDED Requirements

### Requirement: The area "Đơn hàng" shows each page to its permission

The menu SHALL have the area "Đơn hàng" with "Đơn hàng" (`order.view`), "Trả hàng" (`return.view`) and "Cờ COD" (`cod_flag.view`). A member SHALL see only the pages of the permissions held and SHALL start on the first of them. The group form SHALL offer the seven permissions under the area, SHALL mark `return.decide` as sensitive and SHALL tick the view permission along with the one that needs it.

#### Scenario: Order area: Menu and start
- **WHEN** a member holds `return.view` only, and another `order.view` and `cod_flag.view`
- **THEN** the first sees one item and starts on the returns, the second sees two and starts on the orders
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `an order member sees the pages of the permissions held`

#### Scenario: Order area: A refused address
- **WHEN** a member with `return.view` only opens the address of an order
- **THEN** the page shows "Không có quyền" and no call reaches the gateway
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `refuses an order page without order.view`

#### Scenario: Order area: The group form
- **WHEN** the owner ticks `return.decide`
- **THEN** `return.view` is ticked along and the sensitive mark asks for a confirmation
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks return.view along and asks before return.decide`

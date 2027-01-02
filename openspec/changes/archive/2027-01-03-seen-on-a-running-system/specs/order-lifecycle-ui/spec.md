## MODIFIED Requirements

### Requirement: The seller dashboard shows what to ship and by when

The seller dashboard SHALL show a "Cần gửi" KPI equal to the `status_counts` of PENDING plus PAID, SHALL show "Quá hạn: N" with the cell highlighted when N > 0 orders that are PAID, or PENDING with payment method COD, have `ship_by` strictly before now, and SHALL omit the KPI when the order list cannot be loaded. The seller order detail SHALL show "Hạn gửi: <date>" from `ship_by`, and the seller order list SHALL show it only for an order that still waits (PENDING, or PAID), with a danger "Quá hạn" tag for a still-shippable order past it.

#### Scenario: Order lifecycle: the to-ship count is pending plus paid
- **WHEN** `ListSellerOrders` answers `status_counts` of 7 PENDING, 5 PAID, 100 SHIPPED and 900 COMPLETED
- **THEN** "Cần gửi" is 12
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/kpi.test.ts` `uses the counted totals and status_counts, not page lengths`

#### Scenario: Order lifecycle: overdue shipments are highlighted
- **WHEN** 3 to-ship orders have `ship_by` of 1 hour ago, exactly now and 1 hour ahead
- **THEN** the cell shows "Quá hạn: 1" (the order at exactly now is not overdue) and carries the danger highlight, and with no overdue order it shows no "Quá hạn" text
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/shipBy.test.ts` `an order is overdue only strictly after its ship-by time`; `apps/seller/src/features/seller/domain/kpi.test.ts` `to-ship carries the overdue note only above zero`; `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `counts overdue orders of the to-ship page`

#### Scenario: Order lifecycle: the to-ship KPI is omitted when orders fail to load
- **WHEN** `ListSellerOrders` fails
- **THEN** the dashboard shows no "Cần gửi" cell and the existing "Không tải được danh sách đơn hàng." alert
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `orders failure keeps the listing KPIs`

#### Scenario: Order lifecycle: seller orders show the ship-by deadline
- **WHEN** the seller order list and detail are rendered for a PAID order with `ship_by` in the past, one with `ship_by` in the future, and a PENDING online order with no `ship_by`
- **THEN** the first shows "Hạn gửi:" with its date and a "Quá hạn" tag, the second shows the date and no tag, the third shows "-" and no tag
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipByLabel.test.tsx` `ship-by shown with overdue tag`

#### Scenario: Order lifecycle: a session without seller scope sees no seller orders
- **WHEN** a signed-in session without scope `listing.write` opens `/seller`
- **THEN** the seller layout renders the onboarding screen (button "Đồng ý và trở thành Người Bán") without rendering its children, so `ListSellerOrders` is never called and no "Cần gửi" cell is shown
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `no seller orders without listing scope`

#### Scenario: Order lifecycle: the seller dashboard flags an overdue order
- **WHEN** the stack runs with the short ship-by of the lifecycle overlay and a seller has a paid order left unshipped past it
- **THEN** the seller dashboard shows "Cần gửi" with "Quá hạn: 1" and the seller order detail shows "Hạn gửi" with the "Quá hạn" tag
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Order lifecycle: overdue shipments are highlighted] counts overdue orders of the to-ship page`

#### Scenario: Order lifecycle: a finished order names no deadline
- **WHEN** the seller order list holds a shipped, a completed and a cancelled order with a `ship_by`
- **THEN** none of the rows shows "Hạn gửi"
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipByLabel.test.tsx` `names no deadline on a %s order`

## ADDED Requirements

### Requirement: The order list shows which orders share a checkout

An order row SHALL show the label "Đặt cùng lúc với đơn khác" when another order on the shown page of the list has the same `checkout_id`. An order without a `checkout_id`, or whose checkout has no other order on the page, SHALL have no label.

#### Scenario: Order visibility: Orders of one checkout are labelled
- **WHEN** the list shows two orders of one checkout, one order of another checkout and two orders without a checkout id
- **THEN** the two orders of the shared checkout show the label and the other three do not
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `labels the orders that share a checkout and no other order`

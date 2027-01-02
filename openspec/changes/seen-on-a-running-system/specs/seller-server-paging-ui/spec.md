## MODIFIED Requirements

### Requirement: Seller orders page is fetched one page at a time

`/seller/orders` SHALL fetch only the displayed page through `OrderService.ListSellerOrders` with `page_size` 20, `statuses` taken from the status tab and `query` taken from the URL `q`, and SHALL render the tab badges from `status_counts` of that same response. The page SHALL NOT call `ListSellerOrders` without `page`. Tab "Chờ xử lý" SHALL map to PENDING and PAID, "Đang giao hàng" to SHIPPED, "Đã hoàn thành" to COMPLETED, "Đã hủy" to CANCELLED and "Tất cả" to no status filter. The page SHALL be reachable only by a principal holding the `listing.write` scope.

#### Scenario: First page of a large shop

- **WHEN** a seller with 5,000 orders opens `/seller/orders`
- **THEN** the table shows 20 rows, the "Tất cả" badge shows 5000, and the seller app issued exactly one `ListSellerOrders` call with `page_size` 20
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `First page of a large shop: one listSellerOrdersPage call, no full-list call, ALL badge from status_counts`

#### Scenario: Status tab filters on the server

- **WHEN** the seller opens `/seller/orders?status=shipped`
- **THEN** every row has status "Đang giao hàng" and the "Đang giao hàng" badge equals the number of SHIPPED orders of the seller
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Status tab filters on the server: the tab maps to statuses and the badge equals the SHIPPED count`, `contexts/ordering/order/internal/store/seller_orders_paged_test.go` `TestListSellerOrdersStatuses_OneStatusTab`

#### Scenario: Badges stay stable while searching

- **WHEN** the seller opens `/seller/orders?status=shipped&q=<8-char order id prefix>`
- **THEN** the table shows only the matching order and the "Tất cả" badge still shows the count of all orders matching the query
- **VERIFIED BY**: `contexts/ordering/order/internal/store/seller_orders_paged_test.go` `TestListSellerOrdersCounts_FollowTheQuery`, `contexts/ordering/order/internal/store/seller_orders_paged_test.go` `TestListSellerOrdersQuery_OrderIDPrefix`

#### Scenario: Next page uses the returned cursor

- **WHEN** the seller clicks "Trang sau" on page 1 of 45 orders
- **THEN** the URL holds `cursor` and `page=2`, the table shows the remaining 20 orders after the first 20, and no order of page 1 appears again
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Next page uses the returned cursor: Trang sau links to next_cursor with page=2`

#### Scenario: Last page has no next link

- **WHEN** the seller opens the last page of the list
- **THEN** "Trang sau" is shown disabled and is not a link, and the table shows between 1 and 20 rows
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Last page has no next link: empty next_cursor hides Trang sau and shows 1 to 20 rows`

#### Scenario: Query is trimmed to 100 characters

- **WHEN** the seller opens `/seller/orders?q=` followed by 150 characters
- **THEN** the request carries a `query` of 100 characters and the page renders without an error
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Query is trimmed to 100 characters: the request carries 100 characters and the page renders`

#### Scenario: Orders page unknown cursor shows the retry state

- **WHEN** the seller opens `/seller/orders?cursor=not-a-cursor`
- **THEN** the page shows the error Alert "Không tải được danh sách đơn hàng" with a "Thử lại" link to `/seller/orders` without `cursor`
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Orders page unknown cursor shows the retry state: Alert with a cursor-free Thử lại link`

#### Scenario: Changing tab or search resets the position

- **WHEN** the seller is on page 3 and selects the "Đã hoàn thành" tab
- **THEN** the URL contains neither `cursor` nor `page` and the first page of completed orders is shown
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Changing tab or search resets the position: tab links carry neither cursor nor page`

#### Scenario: No match shows the empty result

- **WHEN** the seller searches a text that matches no order
- **THEN** the page shows "Không có kết quả" with a "Xóa bộ lọc" link to `/seller/orders`
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `No match shows the empty result: Không có kết quả with Xóa bộ lọc to the bare list`

#### Scenario: A non-seller principal is denied

- **WHEN** a buyer principal without the `listing.write` scope opens `/seller/orders`
- **THEN** the page renders no order row and no `ListSellerOrders` call is made
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `A non-seller principal is denied: no row and no ListSellerOrders call`

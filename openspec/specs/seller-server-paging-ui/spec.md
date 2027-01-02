# seller-server-paging-ui Specification

## Purpose
Defines how the seller app pages, searches and counts orders and listings through the server-side filters instead of loading and slicing whole lists in Next.js.

## Requirements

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

### Requirement: Seller dashboard reads bounded data

`/seller` SHALL NOT render a product list. The KPI "Tổng sản phẩm" SHALL equal `page.total` of an unfiltered `ListMyListings` call and "Đang bán" SHALL equal `page.total` of a `PUBLISHED`-filtered call. The KPI "Cần gửi" SHALL equal the `status_counts` of PENDING plus PAID. The recent-orders block SHALL show the 5 newest orders from one `ListSellerOrders` call with `page_size` 5. The dashboard SHALL make no call that walks cursors.

`/seller/products` SHALL render the product Table List from `ListingService.ListMyListings` with `page_size` 20, `statuses` from the URL status filter and `query` from the URL `q`, and SHALL NOT filter or slice the listings in the seller app.

#### Scenario: KPIs of a large catalogue

- **WHEN** a seller with 2,000 listings (1,200 published) opens `/seller`
- **THEN** "Tổng sản phẩm" shows 2000 and "Đang bán" shows 1200
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[KPIs of a large catalogue] shows counted totals and the to-ship count from status_counts`

#### Scenario: Orders source down degrades only its blocks

- **WHEN** `ListSellerOrders` fails while `/seller` renders
- **THEN** the page answers HTTP 200, the "Cần gửi" KPI is omitted, the recent-orders block shows its error state with a retry link, and the listing KPIs still render
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Orders source down degrades only its blocks] orders failure keeps the listing KPIs`

#### Scenario: Listings source down keeps the order blocks

- **WHEN** `ListMyListings` fails while `/seller` renders
- **THEN** the recent-orders block and the "Cần gửi" KPI still render
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Listings source down shows the retry state] a listing failure keeps the order blocks`

#### Scenario: A principal without the seller scope is denied

- **WHEN** a buyer principal without the `listing.write` scope opens `/seller`
- **THEN** the page renders no listing or order row and makes no `ListMyListings` or `ListSellerOrders` call
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[A principal without the seller scope is denied] no rows and no listing or order call`

#### Scenario: Status filter runs in listing

- **WHEN** the seller opens `/seller/products?status=draft`
- **THEN** every row is a draft listing and the request carried `statuses = [DRAFT]`
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[Status filter runs in listing] status=draft sends statuses DRAFT and shows the returned rows`

#### Scenario: Title search runs in listing

- **WHEN** the seller opens `/seller/products?q=áo thun`
- **THEN** every row title contains "áo thun" ignoring case and the request carried `query = "áo thun"`
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[Title search runs in listing] q is sent as query and rows are not filtered again in the app`

#### Scenario: Next product page uses the cursor

- **WHEN** the seller clicks "Trang sau" under the product table
- **THEN** the URL holds `cursor` and `page=2` and the table shows listings not shown on page 1
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[Next product page uses the cursor] opening cursor+page=2 requests that cursor once and shows other rows`

#### Scenario: Listings source down shows the retry state

- **WHEN** `ListMyListings` fails while `/seller/products` renders
- **THEN** the product block shows the error Alert "Không tải được danh sách sản phẩm" with a "Thử lại" link
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `an Alert with retry replaces the table when the list read fails`

#### Scenario: An unknown product cursor shows the retry state

- **WHEN** the seller opens `/seller/products?cursor=not-a-cursor`
- **THEN** the product block shows the error Alert with a "Thử lại" link to `/seller/products` without `cursor`
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[An unknown product cursor shows the retry state] retry link goes to /seller without cursor`

### Requirement: Listing pickers search on the server

The ads and bundle pickers SHALL load at most 20 own `PUBLISHED` listings per request through `ListMyListings` and SHALL search by typing: after 300 ms without keystrokes the picker SHALL call a server action that sends the trimmed text as `query`. The pickers SHALL NOT call `ListMyListings` more than once per search and SHALL NOT preload the catalogue. The server action SHALL answer only for a principal holding `listing.write`, and a `query` longer than 100 characters SHALL be cut to 100.

#### Scenario: Picker opens with the first options

- **WHEN** a seller with 2,000 listings opens `/seller/ads`
- **THEN** the picker lists at most 20 published listings and the page issued one `ListMyListings` call
- **VERIFIED BY**: `apps/seller/src/features/seller/ListingPicker.test.tsx` `Picker opens with the first options: one empty-query search on mount lists at most 20`, `apps/seller/src/features/seller/actions.test.ts` `searchMyListingsAction`

#### Scenario: Typing narrows the options

- **WHEN** the seller types "quần" in the bundle picker and waits 300 ms
- **THEN** the picker lists only own published listings whose title contains "quần" ignoring case, at most 20
- **VERIFIED BY**: `apps/seller/src/features/seller/ListingPicker.test.tsx` `Typing narrows the options: search fires after 300 ms of silence and replaces the options`

#### Scenario: Selection survives a new search

- **WHEN** the seller selects two listings in the bundle picker and then searches another text
- **THEN** the two selected listings remain selected and are submitted by "Tạo combo"
- **VERIFIED BY**: `apps/seller/src/features/seller/ListingPicker.test.tsx` `Selection survives a new search: two picked listings are still submitted by Tạo combo`

#### Scenario: Search without a result

- **WHEN** the seller types a text that matches no published listing
- **THEN** the picker shows "Không tìm thấy sản phẩm" and offers no option
- **VERIFIED BY**: `apps/seller/src/features/seller/ListingPicker.test.tsx` `Search without a result: shows the empty text and offers no option`

#### Scenario: Search fails

- **WHEN** `ListMyListings` fails during a picker search
- **THEN** the picker shows "Không tải được sản phẩm" with a retry control and keeps the current selection
- **VERIFIED BY**: `apps/seller/src/features/seller/ListingPicker.test.tsx` `Search fails: shows the error with a retry control, keeps the selection, retry recovers`

#### Scenario: A buyer cannot call the search action

- **WHEN** a principal without the `listing.write` scope invokes `searchMyListingsAction`
- **THEN** the action returns an error and no listing is returned
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `searchMyListingsAction denies a principal without listing.write`

### Requirement: Query text is never logged or persisted

The seller app SHALL NOT write the search `q` value, a cursor or an order row field to any log line, cookie or storage; they SHALL exist only in the URL and in the request in flight.

#### Scenario: Search text stays out of the server logs

- **WHEN** a seller searches `/seller/orders?q=0901234567`
- **THEN** the seller app server output captured during the request does not contain "0901234567"

### Requirement: Earlier cursors are never logged

The access log of the seller app SHALL redact the `back` cursors of the address as it redacts `q` and `cursor`.

#### Scenario: Earlier cursors stay out of the server logs

- **WHEN** a seller opens page 3 of `/seller/orders`
- **THEN** the request line shows `back=REDACTED` and does not contain an earlier cursor
- **VERIFIED BY**: `apps/seller/src/access-log.test.ts` `[Search text stays out of the server logs] q and cursor on seller pages are redacted`

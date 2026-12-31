## MODIFIED Requirements

### Requirement: The order list is a server-rendered Basic List with status tabs and pagination in the URL

`/account/orders` SHALL be a server component. The list filter and page SHALL live in `searchParams`
(`?status=all|pending|paid|shipped|completed|cancelled&page=<n>`, default `all` and `1`), 10 orders per page.
The page SHALL call `listBuyerOrders()` once, filter by status and slice on the server. An unknown `status`
SHALL behave as `all`; a `page` beyond the last page SHALL clamp to the last page. Only the tab bar
(`OrderStatusTabs`) is a client island; `Pagination` renders as links. Each tab SHALL show its order count.
Unauthenticated users SHALL be redirected to `/login`.

#### Scenario: Selecting a status tab updates the URL and the list

- **WHEN** a buyer with orders in several statuses opens `/account/orders` and selects the "Đã hoàn thành" (completed)
  tab
- **THEN** the URL becomes `/account/orders?status=completed`, only completed orders are listed, and `page`
  is reset to 1
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `filters by status and keeps the status in pagination links`

#### Scenario: The list state survives reload and back navigation

- **WHEN** a buyer opens `/account/orders?status=paid&page=2`, then reloads, or navigates away and back
- **THEN** the same tab is active and the same page of orders is shown
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `filters by status and keeps the status in pagination links`

#### Scenario: Pagination links page through the filtered list

- **WHEN** a buyer has 23 orders and opens `/account/orders`
- **THEN** 10 orders are shown with a `Pagination` of 3 pages, and following the "3" link shows the last 3
  orders at `?page=3`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `renders tabs with counts, 10 rows and a 3-page pagination`

#### Scenario: An invalid query falls back safely

- **WHEN** a buyer opens `/account/orders?status=bogus&page=99`
- **THEN** the "all" tab is active and the last page of orders is shown, with no error
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `falls back to all for an invalid query without an error`

#### Scenario: A guest is redirected

- **WHEN** an unauthenticated visitor opens `/account/orders`
- **THEN** they are redirected to `/login`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `redirects a guest to /login`

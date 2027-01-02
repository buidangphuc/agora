## ADDED Requirements

### Requirement: The product list has its own page

`/seller/products` SHALL show the product table under the title "Tất cả sản phẩm" with the action "Thêm sản phẩm". The menu and the links back from a listing SHALL lead to it.

#### Scenario: The product list is opened

- **WHEN** a seller opens `/seller/products`
- **THEN** the title reads as the menu entry and the page offers to add a product
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `is titled like its menu entry and offers to add a product`

#### Scenario: The overview has no product table

- **WHEN** a seller opens `/seller`
- **THEN** the page does not show a product table or a product search
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `leaves the product list to its own page`

#### Scenario: A person without the seller scope gets no product list

- **WHEN** a person without `listing.write` is not allowed on `/seller/products`
- **THEN** no row is shown and `listing` is not called
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[A principal without the seller scope is denied] no rows and no listing call`

#### Scenario: An old list address leads to the product page

- **WHEN** a seller opens `/seller` with `q`, `status`, `page` or `cursor` in the address
- **THEN** the seller is sent to `/seller/products` with the same query
- **VERIFIED BY**: `apps/seller/next.config.test.ts` `sends the old list address of the overview to the product page`

### Requirement: Every seller page has one page header

Every seller page SHALL draw its title with the shared `PageHeader`, with a back link on a page below a list.

#### Scenario: No page draws its own title

- **WHEN** the seller pages are read
- **THEN** each uses `PageHeader` and none is left without it or with its own `h1`
- **VERIFIED BY**: `apps/seller/src/app/seller/pageHeaders.test.ts` `every seller page draws its title with PageHeader`

### Requirement: The seller menu is grouped

The menu SHALL list every seller page once, in a named group, under the title of the page. The folded state SHALL come from a cookie that the server reads.

#### Scenario: The menu groups the pages

- **WHEN** the menu is drawn
- **THEN** each page stands once, not twice, in its group under its title
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `names its groups and gives each page one entry with its own title`

#### Scenario: A listing page marks the product list

- **WHEN** a seller is on the edit or reviews page of a listing
- **THEN** the product list is current and the overview is not
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `treats %s as part of the product list`

#### Scenario: The server draws the menu folded

- **WHEN** a seller with the folded cookie opens a page
- **THEN** the menu is drawn folded, without a jump
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `draws the menu folded from the cookie`

### Requirement: Seller lists read as blocks on a phone

Below `md` every seller table SHALL show a row as a block with the header names as labels and its action at the end, full width.

#### Scenario: An order row on a phone

- **WHEN** the order list is drawn at 375px
- **THEN** a row is a block that does not scroll sideways
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `stacks the order rows on a phone`

#### Scenario: Every seller table stacks

- **WHEN** the seller tables are read
- **THEN** each of them is drawn stacked below `md`
- **VERIFIED BY**: `apps/seller/src/app/seller/lists.test.ts` `every seller table stacks on a phone`

### Requirement: Seller lists can be paged back one step

A cursor list SHALL offer "Trang đầu", "Trang trước" and "Trang sau" with the page number, the way back kept in the URL.

#### Scenario: Back one page

- **WHEN** a seller is on page 3 of a cursor list
- **THEN** "Trang trước" leads to page 2 and not to page 1
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerPagination.test.tsx` `offers the previous page of a cursor list`

#### Scenario: A bad cursor stack is rejected

- **WHEN** a seller opens a cursor list with an invalid way back in the URL
- **THEN** a way back without a position is rejected and the first page is shown
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerPagination.test.tsx` `drops an invalid way back`

#### Scenario: Marketing lists go back

- **WHEN** a seller is on a later page of the flash sales
- **THEN** "Trang trước" leads to the page before, with the same tab and status
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `pages the flash sales back one step`

#### Scenario: Notices have numbered pages

- **WHEN** a seller is on page 2 of the notices
- **THEN** the pager of the other seller lists offers page 1
- **VERIFIED BY**: `apps/seller/src/app/seller/notifications/page.test.tsx` `offers numbered pages of the notices`

### Requirement: One look for status and filters

Seller lists SHALL show a status with `StatusTag` and choose a filter with `FilterBar` or the shared tabs. The order list SHALL offer a tab for cancelled orders.

#### Scenario: A status is a tag with a meaning

- **WHEN** a seller list shows a status
- **THEN** it is a `StatusTag`, coloured by what the status means
- **VERIFIED BY**: `apps/seller/src/app/seller/lists.test.ts` `every status on a list is a StatusTag`

#### Scenario: Cancelled orders have a tab

- **WHEN** a seller chooses "Đã hủy" on the order list
- **THEN** cancelled orders are asked for and not the others
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `offers a tab for cancelled orders`

#### Scenario: An unknown order tab is rejected

- **WHEN** a seller opens the order list with an invalid status
- **THEN** the invalid value is rejected and the tab of all orders is chosen
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `rejects an unknown status tab`

## MODIFIED Requirements

### Requirement: SellerLayout provides a collapsible sidebar and a mobile Drawer

`/seller/**` SHALL render inside `SellerLayout` with the shared `WorkNav`. From 768px it SHALL show a side menu that
stays in view, with the groups "Bán hàng", "Sản phẩm", "Khuyến mãi", "Tiền và báo cáo" and "Gian hàng" under the link to the overview, each
link named as the title of its page, `aria-current="page"` on the longest matching path (the edit and reviews pages of a
listing count as the product list), a toggle that folds it, and a shop card (`Avatar`, the real shop display name, `Tag`;
"Shop #" followed by the first 6 characters of the seller id only when the name is empty). The folded state SHALL be kept in a
cookie and drawn by the server. Without that cookie the menu SHALL fold between 768px and 1023px once the page runs. Below 768px it SHALL show a top bar with a menu button that opens the same groups in a
`Drawer`; the Drawer SHALL close on a link, on a route change and on Escape and return focus to the menu button. A principal without
`listing.write` SHALL see a `Result` (403) with a recovery link to `/`, not the cockpit; an unauthenticated visitor SHALL
be redirected to `/login`.

#### Scenario: Sidebar collapses on desktop

- **WHEN** a seller at a 1280px viewport clicks the collapse toggle
- **THEN** the menu becomes narrow, labels are hidden but each link keeps an accessible name, and the
  content area expands
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `folds, keeps accessible link names and remembers the choice in a cookie`

#### Scenario: A tablet starts with the folded menu

- **WHEN** a seller without a stored choice opens a page at a 768px viewport
- **THEN** the menu is folded
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `folds the menu below lg when no choice is stored`

#### Scenario: A route change closes the Drawer

- **WHEN** the page changes while the Drawer is open, without a menu link
- **THEN** the Drawer is closed
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `closes the drawer on a route change and does not reopen on the way back`

#### Scenario: Navigation opens as a Drawer at 375px

- **WHEN** a seller at a 375px viewport taps the menu button
- **THEN** a Drawer (`role="dialog"`) lists the seller links, the sidebar is not rendered inline, and
  choosing "Quản lý đơn hàng" navigates to `/seller/orders` and closes the Drawer
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `replaces the sidebar with a menu button and its drawer below the md breakpoint`; `apps/seller/src/features/seller/SellerShell.test.tsx` `opens the navigation in a dialog and closes it on a link and on Escape`

#### Scenario: Shop card shows the real shop name

- **WHEN** the seller's shop display name is "Cửa hàng Hoa Mai"
- **THEN** the sidebar shop card shows "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `shows the real shop name on the shop card`

#### Scenario: Empty shop name falls back

- **WHEN** the shop display name is empty
- **THEN** the shop card shows "Shop #" followed by the first 6 characters of the seller id
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `falls back to Shop #`

#### Scenario: Active route is announced

- **WHEN** the seller is on `/seller/wallet`
- **THEN** only the "Ví người bán" link has `aria-current="page"`
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `marks only the current route with aria-current=page`

#### Scenario: Missing scope shows a recovery Result

- **WHEN** a logged-in buyer without `listing.write` opens `/seller`
- **THEN** a `Result` explains the seller role is required and offers a link back to `/`
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `[Users UI: Seller layout shows the seller-account notice to a buyer] shows onboarding in place for a buyer`

### Requirement: The Workplace dashboard shows KPIs, quick actions and recent orders

`/seller` SHALL render (Dashboard › Workplace): a `PageHeader` with the title and a single
primary "Thêm sản phẩm" `Button`; a `Statistic` row (total products, published, low stock <= 5, open orders);
a quick-actions `Card` linking to new product, orders, wallet, ads and bundles; a recent-orders `Table` (up to
5, linking to `/seller/orders/[id]`). The product table SHALL NOT be on this page. The page SHALL be a server component; no
hard-coded metric values are allowed, and a KPI whose data source fails or does not exist SHALL be hidden
rather than shown as a placeholder value.

#### Scenario: KPI row reflects the seller's data

- **WHEN** a seller with 3 published listings, one of them with stock 2, opens `/seller`
- **THEN** the KPI row shows total 3, published 3 and low stock 1, derived from the fetched data
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[KPIs of a large catalogue] shows counted totals and the to-ship count from status_counts`; `apps/seller/src/features/seller/domain/kpi.test.ts` `[KPI row reflects the seller's data] low stock counts first-page listings with stock of 5 or less`

#### Scenario: A KPI without a source is hidden, not zeroed

- **WHEN** the call that feeds a KPI (for example open orders) fails
- **THEN** that `Statistic` cell is not rendered, no placeholder `0` appears in its place, and the other KPIs
  still render
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Orders source down degrades only its blocks] orders failure keeps the listing KPIs`

#### Scenario: No hard-coded metric values

- **WHEN** the Workplace is rendered with an empty gateway response
- **THEN** every `Statistic` shows a value derived from that response (total products 0 only because zero
  listings were returned) and no fixed number from source code
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `derives zero values from empty responses`

#### Scenario: Quick actions navigate

- **WHEN** the seller activates "Ví người bán" in quick actions
- **THEN** the browser navigates to `/seller/wallet`
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `quick actions link to the other seller areas`

#### Scenario: Seller with no orders sees an Empty in recent orders

- **WHEN** the seller has no orders
- **THEN** the recent-orders block shows an `Empty` with a link to `/seller/new`, not a blank area
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `shows an Empty with a link when the seller has no orders`

### Requirement: Product and order tables follow Table List with filters in the URL

The product table on `/seller/products` and the order table on `/seller/orders` SHALL read their state from
`searchParams` (`/seller/products`: `q`, `status`, `page`; `/seller/orders`: `status`, `q`, `page`), render a `Table`
with row keys and a `Pagination` (links) whose page size is 20, and keep filters, tab and page across reload
and browser back/forward. Invalid parameter values SHALL fall back to defaults. Filter changes SHALL reset
`page` to 1. The filter bar (debounced search input) and the quick edit of the product table are the only
client islands on the lists; the tables and the pagination are server-rendered.

#### Scenario: Search is reflected in the URL

- **WHEN** the seller types "iphone" in the product search box on `/seller/products`
- **THEN** the URL becomes `/seller/products?q=iphone` (page reset), and the table shows only matching rows
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerFilterBar.test.tsx` `debounces typing into a single router.replace with the page reset`

#### Scenario: Order status tab is a link and survives reload

- **WHEN** the seller selects the "Đang giao hàng" tab on `/seller/orders` and reloads the page
- **THEN** the URL still contains `status=` for that tab, the same tab is selected, and only shipped orders
  are listed
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Changing tab or search resets the position: tab links carry neither cursor nor page`

#### Scenario: Pagination moves between pages

- **WHEN** a seller with 45 listings opens `/seller/products?page=2`
- **THEN** rows 21-40 are shown, `Pagination` marks page 2 current (`aria-current="page"`), and Previous and
  Next links point at `page=1` and `page=3`
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[Next product page uses the cursor] page 1 links Trang sau with the returned cursor and page=2`, `apps/seller/src/features/seller/SellerPagination.test.tsx` `Next page uses the returned cursor: page 2 shows Trang đầu without cursor and Trang 2`

#### Scenario: Invalid page falls back

- **WHEN** the seller opens `/seller/products?page=abc` or `/seller/products?status=bogus`
- **THEN** the page renders page 1 with the default status, with no error
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `falls back to defaults for invalid page and status`

#### Scenario: No match shows Empty with a clear action

- **WHEN** a filter matches no rows
- **THEN** the table shows an `Empty` ("Không có kết quả") with a "Xoá bộ lọc" link to the unfiltered route
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `offers clearing the filter when a search matches no product`

### Requirement: Layouts are responsive at 375px and desktop

At 375px the seller pages SHALL have no horizontal page scroll: KPI `Statistic` cells in a two-column grid,
table rows shown as stacked blocks below 768px, the filter bar stacked, form actions in a sticky bottom bar, and
`Pagination` links that fit the width. At >= 1024px the layout SHALL show the sidebar, a four-up KPI row and full
tables.

#### Scenario: No page-level horizontal scroll at 375px

- **WHEN** `/seller`, `/seller/orders` and `/seller/orders/<id>` are opened at a 375px viewport
- **THEN** `document.documentElement.scrollWidth` equals the viewport width

#### Scenario: Form actions stay reachable on mobile

- **WHEN** the listing studio is scrolled to the middle at 375px
- **THEN** the Save button remains visible in the sticky bottom bar

#### Scenario: Desktop shows a four-up KPI row

- **WHEN** `/seller` is opened at 1280px
- **THEN** the four KPI `Statistic` cells appear in one row next to the sidebar
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `puts the four KPI cells in one row on desktop`

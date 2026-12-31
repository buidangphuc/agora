## MODIFIED Requirements

### Requirement: Product and order tables follow Table List with filters in the URL

The product table on `/seller` and the order table on `/seller/orders` SHALL read their state from
`searchParams` (`/seller`: `q`, `status`, `page`; `/seller/orders`: `status`, `q`, `page`), render a `Table`
with row keys and a `Pagination` (links) whose page size is 20, and keep filters, tab and page across reload
and browser back/forward. Invalid parameter values SHALL fall back to defaults. Filter changes SHALL reset
`page` to 1. The filter bar (debounced search input) and the quick edit of the product table are the only
client islands on the lists; the tables and the pagination are server-rendered.

#### Scenario: Search is reflected in the URL

- **WHEN** the seller types "iphone" in the product search box on `/seller`
- **THEN** the URL becomes `/seller?q=iphone` (page reset), and the table shows only matching rows
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerFilterBar.test.tsx` `debounces typing into a single router.replace with the page reset`

#### Scenario: Order status tab is a link and survives reload

- **WHEN** the seller selects the "Đang giao hàng" tab on `/seller/orders` and reloads the page
- **THEN** the URL still contains `status=` for that tab, the same tab is selected, and only shipped orders
  are listed
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Changing tab or search resets the position: tab links carry neither cursor nor page`

#### Scenario: Pagination moves between pages

- **WHEN** a seller with 45 listings opens `/seller?page=2`
- **THEN** rows 21-40 are shown, `Pagination` marks page 2 current (`aria-current="page"`), and Previous and
  Next links point at `page=1` and `page=3`
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Next product page uses the cursor] page 1 links Trang sau with the returned cursor and page=2`, `apps/seller/src/features/seller/SellerPagination.test.tsx` `Next page uses the returned cursor: page 2 shows Trang đầu without cursor and Trang 2`

#### Scenario: Invalid page falls back

- **WHEN** the seller opens `/seller?page=abc` or `/seller?status=bogus`
- **THEN** the page renders page 1 with the default status, with no error
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `falls back to defaults for invalid page and status`

#### Scenario: No match shows Empty with a clear action

- **WHEN** a filter matches no rows
- **THEN** the table shows an `Empty` ("Không có kết quả") with a "Xoá bộ lọc" link to the unfiltered route
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `offers clearing the filter when a search matches no product`

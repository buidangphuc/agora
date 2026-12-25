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

- **WHEN** the seller selects the "Đang giao" tab on `/seller/orders` and reloads the page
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

## ADDED Requirements

### Requirement: The seller edits price and stock in the product table

The product table SHALL have a button "Sửa nhanh" that turns price and stock of every product of the page, and of their variants, into
inputs. The stock SHALL be sent as the typed value minus the shown one. Changed rows SHALL be marked, and one bar SHALL save or discard all
changes. After a save, saved rows SHALL show the stored values and refused rows SHALL keep the typed value with the reason and the stored
value. While a save has no answer the seller SHALL only be able to send the same save again.

#### Scenario: Quick edit: three products are saved at once and one conflict stays on its row
- **GIVEN** a seller with three published products on `/seller`, one of which got another price in a second tab
- **WHEN** the seller opens "Sửa nhanh", changes the price of all three and saves
- **THEN** two rows are saved, the third shows the conflict and the stored price, and the product page of a saved product shows its new price to a buyer

#### Scenario: Quick edit: only changed rows are sent
- **WHEN** the seller changes the price of one product and the stock of one variant from 5 to 8 and presses Enter
- **THEN** the save has two updates, the price with the shown price and the stock as a delta of 3 with the shown stock
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `sends only the changed rows, stock as a difference`

#### Scenario: Quick edit: results stay on their rows
- **WHEN** the answer has `OK` for one row and `CONFLICT` for another
- **THEN** the first row shows its stored values and "Đã lưu", and the second keeps the typed price with the reason and the stored price
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `keeps a refused row with its reason and the stored value`

#### Scenario: Quick edit: a save without an answer is sent again unchanged
- **WHEN** the save gets no answer
- **THEN** the inputs are locked, and "Gửi lại" sends the same updates with the same key
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `sends the same save with the same key after a lost answer`, `apps/seller/src/features/seller/offerActions.test.ts` `tells a lost answer from a refusal`

#### Scenario: Quick edit: a wrong value is not sent
- **WHEN** the seller types a price of 0, a price with a fraction, or a stock of -1
- **THEN** the message is at the field and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `names a wrong value at its field and sends nothing`

#### Scenario: Quick edit: leaving with changes asks first
- **WHEN** the seller has changes and follows a link or closes the tab
- **THEN** the browser asks first, and it does not ask after the changes are discarded
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `asks before leaving with changes`

#### Scenario: Quick edit: a locked product cannot be edited
- **WHEN** a product of the page is banned or held
- **THEN** its inputs are disabled
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `locks the inputs of a banned product`

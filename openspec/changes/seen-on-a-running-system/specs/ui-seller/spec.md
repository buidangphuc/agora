## MODIFIED Requirements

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
- **THEN** the table shows an `Empty` ("Không có kết quả") with a "Xóa bộ lọc" link to the unfiltered route
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `offers clearing the filter when a search matches no product`

### Requirement: Deleting a listing uses a confirm Modal with pending and toast feedback

The row action "Xóa" SHALL open a `Modal` (`role="dialog"`, `aria-labelledby`) naming the listing and stating
the action cannot be undone, with a cancel `Button` and a danger confirm `Button`. While `deleteListingAction`
is pending the confirm button SHALL be `isLoading` and disabled, and the cancel/close controls disabled. On
`{ ok: true }` the Modal closes, the row disappears (`revalidatePath("/seller")`) and a success toast shows;
on `{ ok: false, error }` the Modal stays open with an `Alert` and no toast. The native `confirm()` SHALL
NOT be used.

#### Scenario: Delete requires confirmation

- **WHEN** the seller activates "Xóa" on a row
- **THEN** a Modal opens focused on the cancel button and the listing is not deleted until the seller confirms
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `asks for confirmation, focused on Cancel, and deletes nothing yet`

#### Scenario: Confirm shows pending then success

- **WHEN** the seller confirms deletion
- **THEN** the confirm button shows a spinner and is disabled, and after success the Modal closes, a success
  toast appears and the row is gone from the table
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `shows pending then closes with a success toast`

#### Scenario: Failed delete keeps the Modal open

- **WHEN** `deleteListingAction` returns `{ ok: false, error }`
- **THEN** the Modal stays open, shows the error in an `Alert` without a toast and the confirm button is enabled
  again
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `keeps the Modal open with an Alert and error toast on failure`

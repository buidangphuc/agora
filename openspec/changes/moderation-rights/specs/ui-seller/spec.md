## MODIFIED Requirements

### Requirement: Deleting a listing uses a confirm Modal with pending and toast feedback

The row action "Xoá" SHALL open a `Modal` (`role="dialog"`, `aria-labelledby`) naming the listing and stating
the action cannot be undone, with a cancel `Button` and a danger confirm `Button`. While `deleteListingAction`
is pending the confirm button SHALL be `isLoading` and disabled, and the cancel/close controls disabled. On
`{ ok: true }` the Modal closes, the row disappears (`revalidatePath("/seller")`) and a success toast shows;
on `{ ok: false, error }` the Modal stays open with an `Alert` and an error toast. The native `confirm()` SHALL
NOT be used.

#### Scenario: Delete requires confirmation

- **WHEN** the seller activates "Xoá" on a row
- **THEN** a Modal opens focused on the cancel button and the listing is not deleted until the seller confirms
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `asks for confirmation, focused on Cancel, and deletes nothing yet`

#### Scenario: Confirm shows pending then success

- **WHEN** the seller confirms deletion
- **THEN** the confirm button shows a spinner and is disabled, and after success the Modal closes, a success
  toast appears and the row is gone from the table
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `shows pending then closes with a success toast`

#### Scenario: Failed delete keeps the Modal open

- **WHEN** `deleteListingAction` returns `{ ok: false, error }`
- **THEN** the Modal stays open, shows the error in an `Alert`, an error toast appears and the confirm button
  is enabled again
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `keeps the Modal open with an Alert and error toast on failure`

### Requirement: The listing studio is a validated, pending-aware form

`/seller/new` and `/seller/[id]/edit` SHALL render `ListingForm` as a Basic/Advanced Form of `Card` sections
(basic info, media, price and stock, variants, status) built from `FormItem` with `Input`, `Select` and `Radio`.
Required fields (title, price > 0, stock >= 0, category) SHALL show an inline `FormItem` error after blur or
submit and server-side `SellState` errors on the matching field. Submit SHALL set the primary `Button`
`isLoading` and disable all sections' controls until the action settles, and SHALL show a success toast (and a
`Result` link to the listing on create) or an error `Alert` plus toast. The hidden `imageKeys` and `variants`
inputs and `saveListingAction` contract are unchanged. `/seller/[id]/edit` for a listing the principal does not
own SHALL show a 403 `Result`, whatever rights the caller holds; an unknown id SHALL show `not-found.tsx`.

#### Scenario: Required field error is announced

- **WHEN** the seller submits the form with an empty title
- **THEN** the title `FormItem` shows an error linked by `aria-describedby`, the Input has
  `aria-invalid="true"`, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `announces a missing title and sends no request`

#### Scenario: Submit is pending and non-repeatable

- **WHEN** the seller submits a valid form
- **THEN** the submit `Button` shows a spinner with unchanged width, is disabled so a second click does
  nothing, and on success a toast "Đã lưu" appears
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `is pending and non-repeatable, then toasts and shows the success Result`

#### Scenario: Create succeeds and the listing appears in the seller's list

- **WHEN** the seller creates a listing with valid data
- **THEN** a success state offers "Xem danh sách" and the new listing appears on `/seller`
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `is pending and non-repeatable, then toasts and shows the success Result`

#### Scenario: Server error is surfaced

- **WHEN** `saveListingAction` returns `{ ok: false, message }`
- **THEN** an `Alert` at the top of the form shows the message, an error toast appears, the entered values are
  preserved and the submit button is enabled
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `surfaces a server error, keeps the values and re-enables submit`

#### Scenario: Editing someone else's listing is refused

- **WHEN** a seller or an admin opens `/seller/<id>/edit` of a listing owned by another seller
- **THEN** a 403 `Result` with a link back to `/seller` is shown and the form is not rendered
- **VERIFIED BY**: `apps/seller/src/app/seller/studio.test.tsx` `shows a 403 Result and no form for someone else's listing`, `apps/seller/src/app/seller/studio.test.tsx` `an admin may not edit the listing of somebody else`

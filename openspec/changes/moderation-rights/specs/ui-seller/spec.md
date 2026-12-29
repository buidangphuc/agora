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

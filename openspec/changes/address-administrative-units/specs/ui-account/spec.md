## MODIFIED Requirements

### Requirement: Address book supports add, edit, delete and set-default with feedback

`/account/addresses` SHALL list addresses as cards (recipient, phone, full address, a "Mặc định" `Tag` on the
default) with a primary "Thêm địa chỉ mới" `Button`. Create and edit SHALL open a `Modal` form built from
`Input` and the unit lists of `address-administrative-units`; delete SHALL open a confirm `Modal` (no `window.confirm`). Every action SHALL be a Server
Action returning `{ ok, error?, data? }`, call `revalidatePath("/account/addresses")`, show a pending state on
its button, and finish with a success or error toast.

#### Scenario: Adding an address

- **WHEN** a buyer submits a valid address in the add `Modal`
- **THEN** the submit button is pending during the request, the modal closes, a success toast appears and the
  new address card is in the list
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `adds an address: validates, sends, toasts and closes`; `apps/buyer/src/features/address/address.test.tsx` `is pending while the action runs`; `apps/buyer/src/features/address/actions.test.ts` `creates the address, revalidates, and returns it as data`; `apps/buyer/src/app/(shop)/account/addresses/page.test.tsx` `renders inside the AccountShell with the address list`; `apps/buyer/src/lib/gateway/addresses.test.ts` `listAddresses maps proto addresses to view models`; `contexts/identity/identity/internal/rpc/address_test.go` `TestAddressHandler`

#### Scenario: Delete requires confirmation

- **WHEN** a buyer clicks "Xóa" on a non-default address
- **THEN** a confirm `Modal` names the recipient, and the address is deleted only after the confirm button is
  pressed; cancelling or pressing Escape leaves the list unchanged and returns focus to "Xóa"
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `delete asks for confirmation naming the recipient`, `apps/buyer/src/features/address/address.test.tsx` `cancelling with Escape leaves the list unchanged and refocuses Xóa`, `apps/buyer/src/features/address/address.test.tsx` `deletes only after the confirm button is pressed`

#### Scenario: A failed mutation reports an error and keeps state

- **WHEN** set-default fails because the gateway returns an error
- **THEN** an error toast is shown, the previous default keeps its "Mặc định" `Tag`, and the button is enabled
  again
- **VERIFIED BY**: `contexts/identity/identity/internal/store/address_pg_test.go` `TestSetDefaultOnDeletedAddressKeepsCurrentDefault`, `apps/buyer/src/features/address/address.test.tsx` `a failed set-default shows an error toast and re-enables the button`

#### Scenario: Empty address book

- **WHEN** the buyer has no addresses
- **THEN** an `Empty` block with the description "Bạn chưa có địa chỉ nhận hàng nào." and a "Thêm địa chỉ ngay"
  action is shown
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `renders the empty state with its action`

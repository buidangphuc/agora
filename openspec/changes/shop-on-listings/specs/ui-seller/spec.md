## MODIFIED Requirements

### Requirement: The seller can set the shop display name

The seller area SHALL provide a shop profile form (a `/seller/shop` page linked from the sidebar, Ant Pro
Basic Form) with a `FormItem` for the shop display name, saved through a Server Action that calls
`ShopService.UpdateShop` with the name and the version that was read. The field SHALL be trimmed, required to be 1–80 characters, show inline validation, a
pending submit, and a success or error toast, and SHALL be pre-filled with the current name.

#### Scenario: Saving a new shop name is reflected on the storefront

- **WHEN** a seller enters "Nhà Sách An Nhiên" and submits the shop profile form
- **THEN** the submit button shows pending, a success toast appears, and the shop page and the PDP
  shop header show "Nhà Sách An Nhiên"
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopProfileForm.test.tsx` `saves a new name: pending, then a success toast`, `e2e/tests/e2e/features/shop/shop_everywhere.feature` `Shop name: The same everywhere`

#### Scenario: An empty or too long name is rejected inline

- **WHEN** a seller submits a blank name or one longer than 80 characters
- **THEN** no request is sent and the field shows an inline error linked by `aria-describedby`
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopProfileForm.test.tsx` `rejects a blank name inline and sends nothing`

## ADDED Requirements

### Requirement: The seller names the shop while accepting the terms

The onboarding screen SHALL have a required field "Tên shop" that says that buyers see the name. It SHALL be filled with "Shop " plus the display name of the account, and be empty when the account has none or the name cannot be read within 2 seconds. The accept action SHALL apply the shop name rule of the shop page before `BecomeSeller`. After `BecomeSeller` it SHALL save the name with the new access token through `UpsertStorefront` before the redirect, and keep the other fields of a stored shop. A failure to save the name SHALL NOT stop the redirect to `/seller/new`.

#### Scenario: First shop name: The field is filled from the account
- **WHEN** the onboarding screen renders for an account with the display name "An", for one without a display name, and while `GetMyAccount` fails
- **THEN** the field holds "Shop An" in the first case and is empty in the others
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `fills the shop name from the display name of the account`, `apps/seller/src/lib/gateway/account.test.ts` `an account without a name or an answer suggests nothing`

#### Scenario: First shop name: The name is saved with the new token
- **WHEN** the buyer accepts with the name " Shop An "
- **THEN** `UpsertStorefront` runs after `BecomeSeller` with the new token, the id of the caller and the name "Shop An", and then the action redirects to `/seller/new`
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `saves the shop name with the new token before the redirect`

#### Scenario: First shop name: An invalid name stops before the role
- **WHEN** the buyer accepts with an empty name, a name of 81 characters or one with a control character
- **THEN** the screen shows the text of the shop name rule, `BecomeSeller` is not called and no cookie changes
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `an invalid shop name asks for no seller role`, `apps/seller/src/features/seller/SellerOnboarding.test.tsx` `an invalid shop name is shown at the field and sends nothing`

#### Scenario: First shop name: A failed save lets the seller in
- **WHEN** `BecomeSeller` succeeds and `GetStorefront` or `UpsertStorefront` answers UNAVAILABLE
- **THEN** the session cookie holds the new token and the action redirects to `/seller/new` without an error
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `a failed shop name still lets the seller in`

#### Scenario: First shop name: A stored shop keeps its other fields
- **WHEN** the account already has a shop with a banner and a tagline
- **THEN** `UpsertStorefront` carries them with the new name
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `keeps the other fields of a stored shop`

#### Scenario: First shop name: The shop page shows the chosen name
- **WHEN** a freshly registered buyer accepts the terms in the browser with a shop name
- **THEN** the shop page of the buyer app shows that name instead of "Shop #"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_onboarding_ui.feature` `Seller onboarding UI: a buyer becomes a seller in the browser`

## MODIFIED Requirements

### Requirement: The tagline and theme are validated before sending

The form SHALL block submit and show an inline error when the tagline is longer than 120 characters (counted as Unicode code points after trimming) or contains a control character, and when the theme is not one of `default`, `dark`, `festive`. An empty tagline SHALL be valid. The server answer remains authoritative: an `INVALID_ARGUMENT` from the action SHALL be shown as an alert with the generic Vietnamese message and the form SHALL keep the seller's input.

#### Scenario: Seller shop UI: a 120-character tagline is accepted and 121 is refused
- **WHEN** the seller enters a tagline of exactly 120 characters and submits, then enters 121 characters and submits
- **THEN** the first submit calls the action once; the second shows "Tagline tối đa 120 ký tự." and calls the action zero more times
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/domain/shopBranding.test.ts` `tagline boundary at 120`

#### Scenario: Seller shop UI: a control character in the tagline is refused
- **WHEN** the tagline contains a newline or a NUL character and the seller submits
- **THEN** the form shows "Tagline không được chứa ký tự điều khiển." and the action is not called
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/domain/shopBranding.test.ts` `tagline control characters`

#### Scenario: Seller shop UI: an empty tagline clears the tagline only
- **WHEN** the seller empties the tagline of a storefront with a banner and featured ids and saves
- **THEN** `UpsertStorefront` is called with `tagline` empty and the banner, featured ids and theme unchanged
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/actions.test.ts` `empty tagline keeps other fields`

#### Scenario: Seller shop UI: a server rejection is shown and the input kept
- **WHEN** the action receives `INVALID_ARGUMENT` from `UpsertStorefront`
- **THEN** the form shows an error alert with the generic Vietnamese message, the typed tagline and the chosen featured listings stay in the form, and no success toast appears
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/ShopProfileForm.test.tsx` `server rejection keeps the input`

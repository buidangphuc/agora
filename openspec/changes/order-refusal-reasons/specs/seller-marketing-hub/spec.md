## MODIFIED Requirements

### Requirement: Seller creates a flash sale for own listing

The tab SHALL offer a create form whose listing picker searches only the caller's PUBLISHED listings through
`ListingService.ListMyListings` (`statuses=[PUBLISHED]`, `query`, one page of at most 20 per search) and creates the campaign
with `FlashSaleService.CreateCampaign`, sending a per-form idempotency key and no seller id.

#### Scenario: Picker searches server-side
- **WHEN** a seller types "ao" in the listing picker
- **THEN** one `ListMyListings` call is made with `query="ao"` and `statuses=[PUBLISHED]`, no further pages are walked, and at most 20 options are shown
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/marketing/ListingPicker.test.tsx` `Picker searches server-side: one ListMyListings call with query and PUBLISHED, no more pages, at most 20 options`

#### Scenario: Valid campaign is created and listed
- **WHEN** a seller picks a published listing and submits sale price 50000, cap 10 and a future window
- **THEN** `CreateCampaign` is called once and a SCHEDULED row appears in the list within 2 s

#### Scenario: Double submit creates one campaign
- **WHEN** a seller double-clicks the submit button
- **THEN** exactly one campaign exists afterwards
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `double submit sends one CreateCampaign with one idempotency key`

#### Scenario: Missing listing is rejected before any call
- **WHEN** a seller submits the form without picking a listing
- **THEN** an inline error is shown and no RPC is called
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `rejects a missing listing before any call`

#### Scenario: Sale price of zero or cap below one is rejected
- **WHEN** a seller submits sale price 0 or cap 0
- **THEN** an inline error is shown and no RPC is called
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `rejects sale price 0 and cap 0 before any call`

#### Scenario: Server rejection is shown and nothing is created
- **WHEN** the RPC answers INVALID_ARGUMENT or FAILED_PRECONDITION, for example a sale price not below the listing price
- **THEN** the generic Vietnamese message is shown without the server text, the form keeps its values and the list is unchanged
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `shows the server message and keeps the form values`

#### Scenario: Foreign listing id is denied
- **WHEN** a seller posts the create-campaign action with a listing id owned by another seller
- **THEN** the RPC answers PERMISSION_DENIED, an error is shown, and no campaign is created
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/actions.test.ts` `createCampaignAction maps PERMISSION_DENIED for a foreign listing`

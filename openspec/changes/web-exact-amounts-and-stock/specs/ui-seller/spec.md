## ADDED Requirements

### Requirement: A typed dong amount is sent exactly or refused

The listing price, the variant price, the combo price, the ad budget and the bid SHALL be whole numbers of dong that a
JavaScript number holds exactly. The forms SHALL name the field of any other amount, and `saveListingAction`,
`createBundleAction` and `createAdCampaignAction` SHALL refuse it with a message before any call. No amount SHALL be cut or
rounded. A variant without its own price SHALL be sent with 0, which means the price of the listing.

#### Scenario: A fraction is refused before any call

- **WHEN** a seller submits 500.4, 500.5, 29990.9 or 9007199254740993 as any of these amounts
- **THEN** the action returns `ok: false` with a message and the service gets no request
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is refused with a message and nothing is sent`, `apps/seller/src/features/seller/amounts.property.test.ts` `any typed amount is sent exactly or refused`

#### Scenario: A whole amount is sent unchanged

- **WHEN** a seller submits 500, 501, 29999, 29990001 or 9007199254740991 as any of these amounts
- **THEN** the request holds exactly that amount
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is sent unchanged`

#### Scenario: The form names the field with the fraction

- **WHEN** a seller submits a listing whose second variant costs 1000.5, a combo of 100.5, or an ad with a budget of 5000.5 and a bid of 500.5
- **THEN** the message is linked to that field, the other variant has no error, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `names a fraction at the variant that has it and sends no request`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the combo price and sends nothing`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the ad budget and in the bid and sends nothing`

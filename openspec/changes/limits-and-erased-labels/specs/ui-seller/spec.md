## MODIFIED Requirements

### Requirement: A typed dong amount is sent exactly or refused

The listing price, the variant price, the combo price, the ad budget and the bid SHALL be whole numbers of dong that a
JavaScript number holds exactly. The listing price and the variant price SHALL be at most 1,000,000,000,000. The forms SHALL name the field of any
other amount, and `saveListingAction`, `createBundleAction` and `createAdCampaignAction` SHALL refuse it with a message before
any call. No amount SHALL be cut or rounded. A variant without its own price SHALL be sent with 0, which means the price of the
listing.

#### Scenario: A fraction is refused before any call

- **WHEN** a seller submits 500.4, 500.5, 29990.9 or 9007199254740993 as any of these amounts
- **THEN** the action returns `ok: false` with a message and the service gets no request
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is refused with a message and nothing is sent`, `apps/seller/src/features/seller/amounts.property.test.ts` `any typed amount is sent exactly or refused`

#### Scenario: A whole amount is sent unchanged

- **WHEN** a seller submits 500, 501, 29999 or 29990001 as any of these amounts, 1000000000000 as a listing or variant price, or 9007199254740991 as any other of them
- **THEN** the request holds exactly that amount
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is sent unchanged`

#### Scenario: The form names the field with the fraction

- **WHEN** a seller submits a listing whose second variant costs 1000.5, a combo of 100.5, or an ad with a budget of 5000.5 and a bid of 500.5
- **THEN** the message is linked to that field, the other variant has no error, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `names a fraction at the variant that has it and sends no request`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the combo price and sends nothing`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the ad budget and in the bid and sends nothing`

## ADDED Requirements

### Requirement: The listing form names a value over its limits

The listing form SHALL link a message to the field of a listing or a variant whose price is above 1,000,000,000,000, whose
initial stock is not a whole number from 0 to 2,147,483,647, or whose stock after the typed change is above 2,147,483,647, and
SHALL send no request. `saveListingAction` SHALL refuse such a price or initial stock before any call.

#### Scenario: The form names the listing price or stock over a maximum

- **WHEN** a seller submits 1000000000001 as the listing price, 2147483648 as the initial stock, or a change of a saved listing that makes its stock 2147483648, and then the maximum
- **THEN** the first submit shows "Giá tối đa là 1.000.000.000.000₫.", "Tồn kho tối đa là 2.147.483.647." or "Tồn kho sau điều chỉnh tối đa là 2.147.483.647." at the field and sends nothing, and the second submit is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.limits.test.tsx` `names the %s over the maximum and sends the maximum`

#### Scenario: The action refuses an initial stock outside the limits

- **WHEN** `saveListingAction` gets a new listing with stock 2147483648 or 1.5, and then with 2147483647
- **THEN** the first two return a message for the stock and call no service, and the last is sent unchanged
- **VERIFIED BY**: `apps/seller/src/features/listing/listingLimits.test.ts` `the initial stock %s is refused before any call`, `apps/seller/src/features/listing/listingLimits.test.ts` `the highest initial stock is sent unchanged`

#### Scenario: The form names the variant over a maximum

- **WHEN** a seller types 1000000000001 as the price or 2147483648 as the stock of the second variant and submits, and then types 1000000000000 or 2147483647
- **THEN** the first submit shows "Giá phân loại tối đa là 1.000.000.000.000₫." or "Tồn kho phân loại phải là số nguyên từ 0 đến 2.147.483.647." at that field only and sends nothing, and the second submit is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.variantLimits.test.tsx` `names a variant over the maximum at %s and sends the maximum`

#### Scenario: The form names a stock change over the maximum

- **WHEN** a seller adds 2, and then 1, to a saved variant with stock 2147483646
- **THEN** the first submit shows "Tồn kho sau điều chỉnh tối đa là 2.147.483.647." at the field and sends nothing, and the second submit sends the change of 1
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.variantLimits.test.tsx` `names a stock change that takes a saved variant over the maximum`

#### Scenario: The action refuses a variant stock outside the limits

- **WHEN** `saveListingAction` gets a new variant with stock 2147483648, 1.5 or -1, for a new and for a saved listing, and then with 2147483647
- **THEN** the first three return the message for the variant stock and call no service, and the last is sent unchanged
- **VERIFIED BY**: `apps/seller/src/features/listing/variantLimits.test.ts` `the stock of a new variant of a %s listing has a maximum`

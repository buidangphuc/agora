## ADDED Requirements

### Requirement: The listing form carries brand, origin and weight

The listing form, new and edit, SHALL offer the brand as a choice of the `ListBrands` list or a typed name of at most 50 characters, the country of origin as a choice of the codes that `listing` accepts, and the weight in grams as a whole number from 1 to 1,000,000. None is required. Every save MUST send the four values, because `UpdateListing` replaces them.

#### Scenario: The picked attributes are sent

- **WHEN** a seller picks a brand and a country, types a weight and saves
- **THEN** the save carries the brand code, the country code and the grams
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends the picked brand, origin and weight`, `apps/seller/src/lib/gateway/listings.test.ts` `%s sends brand, origin and weight`, `apps/seller/src/lib/gateway/listings.test.ts` `maps the attributes of a listing and lists the brands`, `apps/seller/src/features/listing/listingAttributes.test.ts` `passes brand, origin and weight to the update`

#### Scenario: A brand outside the list is sent as text

- **WHEN** a seller chooses "Thương hiệu khác" and types a name
- **THEN** the save carries the typed name and no brand code
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends a brand that is not in the list as text`

#### Scenario: An edit keeps the saved attributes

- **WHEN** a seller saves an edited listing without touching its attributes, also when the lists could not be read
- **THEN** the save carries the saved brand, country and weight
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends the saved attributes of an edited listing unchanged`

#### Scenario: A weight outside the limit is refused at its field

- **WHEN** a seller types 0, 1.5 or 1000001 grams and saves
- **THEN** the field shows the limit and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `names the weight %s and sends nothing`, `apps/seller/src/features/listing/listingAttributes.test.ts` `refuses a weight outside the limit before any call`

#### Scenario: The origin list is the list of the service

- **WHEN** the form offers countries of origin
- **THEN** they are the codes that `listing` accepts, with Vietnam first
- **VERIFIED BY**: `apps/seller/src/features/listing/countries.test.ts` `offers exactly the codes the service accepts, Vietnam first`

### Requirement: The listing form shows its limits

The title, the description and a typed brand SHALL show the number of characters against the limit of `FIELD_LIMITS`, and the SKU SHALL take no more than its limit.

#### Scenario: A title over its limit is named

- **WHEN** a seller types a title of 201 characters and saves
- **THEN** the field shows the count and the limit and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `counts the title and names one over 200 characters`

#### Scenario: The other text fields count

- **WHEN** a seller opens a listing with a description, a typed brand and a variant
- **THEN** the two texts show their counts and the SKU is bounded
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `counts the description and the typed brand and bounds the SKU`

### Requirement: The listing form writes money with separators

The listing price and the variant price SHALL be typed in a `MoneyField`, which groups the digits, reads the amount back and sends a plain whole number.

#### Scenario: A typed price is grouped

- **WHEN** a seller types a price and a variant price
- **THEN** both are shown grouped and the price is sent as digits
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `groups the price and the variant price and sends plain numbers`

### Requirement: A failed save of the listing form leads to the first wrong field

After a submit that the form or the service refuses for a field, the focus SHALL be on the first wrong field.

#### Scenario: The form refuses a field

- **WHEN** a seller submits without a category
- **THEN** the category has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the first wrong field of a failed submit`

#### Scenario: The service refuses a field

- **WHEN** the answer of a save names the price
- **THEN** the price has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the field the server refused`

### Requirement: The listing form warns before unsaved work is lost

While the listing form differs from what was last saved, closing the tab or following a link SHALL ask first. The back button is not covered.

#### Scenario: A change makes the form ask

- **WHEN** a seller changes a saved listing and saves it
- **THEN** the form asks before the save and not after it
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `warns only after a change and is quiet after the save`

#### Scenario: Cancel asks

- **WHEN** a seller changes a field and chooses "Hủy"
- **THEN** the form asks before it leaves
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `asks before Hủy drops a change`

#### Scenario: A failed save keeps the warning

- **WHEN** a save is refused
- **THEN** the form still asks
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `keeps warning when the save fails`

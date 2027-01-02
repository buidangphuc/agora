## ADDED Requirements

### Requirement: Custom variant text and SKU are screened

The listing screen SHALL read the custom option texts and SKUs of a listing, and a new one on a published listing SHALL
trigger a new screen.

#### Scenario: A listed term in a variant sends the listing to review

- **WHEN** the owner adds a custom text with a prohibited term to a published listing
- **THEN** the listing is `pending_review` with a keyword flag
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestScreenReadsCustomTextAndSKU`

#### Scenario: The AI screen reads the variant texts first

- **WHEN** a listing is screened whose variant texts, SKUs, brand text and description exceed 8,000 characters together
- **THEN** the listing is `pending_review` without a call to the AI screen, and a shorter one is sent with these texts before the description
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestAIReadsTheExtraTextsBeforeTheDescription`

#### Scenario: A custom text that is too long is refused

- **WHEN** a variant carries a custom text of 51 characters
- **THEN** the write fails with `VARIANT_TEXT_INVALID`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateRefusalsNameTheirCause`

### Requirement: Every category offers listed options

`contracts/variant-options/options.json` SHALL offer sizes for every category and colours for food.

#### Scenario: Every category has a size list

- **WHEN** the option list is read
- **THEN** each of the eight categories has a size list and food has a colour list
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestEveryCategoryHasASizeList`

#### Scenario: A value of another category is not allowed

- **WHEN** a value is checked for a category that does not list it
- **THEN** it is rejected as not listed
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestValuesDependOnTheCategory`

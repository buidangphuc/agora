## ADDED Requirements

### Requirement: Custom variant text and SKU are screened

The listing screen SHALL read the custom option texts and SKUs of a listing, and a new one on a published listing SHALL
trigger a new screen.

#### Scenario: A listed term in a variant sends the listing to review

- **WHEN** the owner adds a custom text with a prohibited term to a published listing
- **THEN** the listing is `pending_review` with a keyword flag
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestScreenReadsCustomTextAndSKU`

### Requirement: Every category offers listed sizes

Each category SHALL have a size list, and food SHALL have a colour list.

#### Scenario: A listed size of a home product is accepted

- **WHEN** a seller creates a home listing with a listed size
- **THEN** the variant is stored with that value
- **VERIFIED BY**: `contracts/variant-options/options_test.go` `TestEveryCategoryHasASizeList`

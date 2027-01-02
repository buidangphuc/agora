## ADDED Requirements

### Requirement: Custom variant text and SKU are screened

The listing screen SHALL read the custom option texts and SKUs of a listing, and a new one on a published listing SHALL
trigger a new screen.

#### Scenario: A listed term in a variant sends the listing to review

- **WHEN** the owner adds a custom text with a prohibited term to a published listing
- **THEN** the listing is `pending_review` with a keyword flag
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestScreenReadsCustomTextAndSKU`

#### Scenario: A custom text that is too long is refused

- **WHEN** a variant carries a custom text of 51 characters
- **THEN** the write fails with `VARIANT_TEXT_INVALID`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateRefusalsNameTheirCause`

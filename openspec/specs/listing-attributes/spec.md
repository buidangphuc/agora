# listing-attributes Specification

## Purpose
Defines brand, origin and weight of a listing and the reasons for which a listing is refused.

## Requirements

### Requirement: A listing has optional attributes

A listing SHALL take no brand or a code of the brand table, a brand text of at most 50 characters that is shown and is no filter, an origin as ISO 3166-1 alpha-2 and a weight of 1 to 1,000,000 grams.

#### Scenario: A listing keeps its attributes

- **WHEN** a seller creates a listing with a brand, a brand text, an origin and a weight
- **THEN** they are stored and returned, the brand text trimmed
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateKeepsTheAttributes`, `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestAttributesAreStoredAndTheBrandIsKnown`

#### Scenario: A wrong attribute is refused with its reason

- **WHEN** a seller names a brand text of 51 characters, a code that is no country or a weight outside 1 to 1,000,000
- **THEN** the call fails with the reason of that rule and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestAttributeRefusalsNameTheirCause`, `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestUnknownBrandNamesItsCause`

#### Scenario: The brand list is readable

- **WHEN** the brand list is read
- **THEN** it holds the seeded brands and `NO_BRAND`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestBrandsAreSeeded`

#### Scenario: The brand text is screened

- **WHEN** the owner adds a brand text with a prohibited term to a published listing
- **THEN** the listing is `pending_review` with a keyword flag
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestScreenReadsTheBrandText`

## ADDED Requirements

### Requirement: A listing has optional brand, origin and weight

A listing SHALL accept no brand or a code of the brand table, a brand text of at most 50 characters that is shown and is
no filter, an origin as ISO 3166 alpha-2 and a weight of 1 to 1,000,000 grams.

#### Scenario: An unknown brand is refused

- **WHEN** a seller saves a listing with a brand code that is not in the table
- **THEN** the write is refused with its reason
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestUnknownBrandIsRefused`

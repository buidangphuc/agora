## ADDED Requirements

### Requirement: A refused listing write names its cause

A refusal of the listing service for a state or a limit SHALL carry an `ErrorInfo` of domain `listing` whose reason
names that cause alone, with the limit as metadata where the rule has one.

#### Scenario: A locked listing is refused as locked

- **WHEN** the owner updates a banned listing
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `LISTING_LOCKED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestLockedListingNamesItsCause`

#### Scenario: A removed reserved variant is refused as reserved

- **WHEN** a write would remove a variant that holds a reservation
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `VARIANT_RESERVED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestRemovedReservedVariantNamesItsCause`

#### Scenario: A stock change below zero is refused as such

- **WHEN** a stock change would leave less than zero
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `STOCK_BELOW_ZERO`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestStockBelowZeroNamesItsCause`

### Requirement: Listing text and codes are checked in the service and the table

A listing SHALL have a trimmed title of 1 to 200 characters, a description of at most 5,000, the currency VND (an empty
one is stored as VND), variant SKUs that are empty or match `[A-Za-z0-9._-]{1,64}`, and variant images that are empty or
a key of the upload service.

#### Scenario: A value outside the rules is refused with its reason

- **WHEN** a seller creates a listing with a value outside these rules
- **THEN** the call fails with the reason of that rule and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateRefusalsNameTheirCause`

#### Scenario: Stored text is trimmed

- **WHEN** a seller creates a listing with spaces around the title and a SKU and no currency
- **THEN** both are stored trimmed and the currency is VND
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateStoresTrimmedTextAndVND`

#### Scenario: Old rows are cleaned before the checks

- **WHEN** migration 0007 runs on rows that break a rule
- **THEN** they are cut, emptied or mapped and the checks are in place
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestMigrationCleansRowsBeforeTheChecks`, `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestCodeChecksListTheGoCodes`

### Requirement: A seller uses a SKU once

A non-empty SKU SHALL belong to at most one variant of a seller.

#### Scenario: A used SKU is refused

- **WHEN** a seller writes a variant with a SKU of another of their variants
- **THEN** the write is refused with `SKU_TAKEN`, another seller may use it, and two variants of one listing can swap theirs
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestSKUIsUniquePerSeller`

### Requirement: A category must exist

A listing write that names a category SHALL be refused when the category does not exist.

#### Scenario: An unknown category is refused

- **WHEN** a seller creates or updates a listing with a category id that does not exist
- **THEN** the write is refused with `CATEGORY_UNKNOWN`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestUnknownCategoryIsRefused`, `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestUnknownCategoryNamesItsCause`

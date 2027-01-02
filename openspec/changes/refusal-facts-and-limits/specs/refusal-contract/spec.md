## ADDED Requirements

### Requirement: The shared table names the metadata a client may see

Each row of `contracts/testdata/refusal-reasons.json` SHALL list in `metadata` the keys that its service sends. The gateway SHALL forward exactly these keys for `FAILED_PRECONDITION`, `INVALID_ARGUMENT`, `RESOURCE_EXHAUSTED` and `ALREADY_EXISTS`, and SHALL drop every other key. A fact that names another person or quotes a staff note SHALL NOT be a key of any row. The contract test SHALL fail for metadata that it cannot give to a reason.

#### Scenario: Refusal contract: Each row names the metadata of its service

- **WHEN** a service sends a metadata key that the row does not name, or the row names a key that the service does not send
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_metadata_contract_test.go` `TestEveryRefusalRowNamesTheMetadataTheServiceSends`

#### Scenario: Refusal contract: The gateway list is the table

- **WHEN** the gateway lets through a key that no row names, or drops one that a row names
- **THEN** the gateway test fails
- **VERIFIED BY**: `edge/gateway/internal/edge/public_metadata_test.go` `TestThePublicMetadataIsWhatTheTableNames`

#### Scenario: Refusal contract: The named metadata reaches the client

- **WHEN** an upstream refuses with the metadata of a row and one more key
- **THEN** the client receives the keys of the row and not the other one
- **VERIFIED BY**: `edge/gateway/internal/edge/public_metadata_test.go` `TestTheMetadataOfEveryRowReachesTheClient`

### Requirement: The limits of the forms stand in one table

`contracts/testdata/field-limits.json` SHALL hold each limit that a form needs, as `context.field` with `min`, `max` and `unit`. A limit that depends on data of the caller, such as the featured listings of a plan, is not in the table: the client reads it from the entitlement or from the refusal metadata. Each service of the table SHALL compare its entries with its constants in both directions, and `packages/web/contract` SHALL export the same table as constants.

#### Scenario: Form limits: A service with another limit fails

- **WHEN** a service has another limit than the shared file, or a field the file lacks
- **THEN** the test of that service fails
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/field_limits_test.go` `TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService`

#### Scenario: Form limits: The web reads the same limits

- **WHEN** the constant of the web differs from the shared file
- **THEN** the web test fails
- **VERIFIED BY**: `packages/web/contract/src/field-limits.test.ts`

### Requirement: Public texts have one check

`engagement` and `shop` SHALL check public texts with `packages/go/pkg/textcheck`.

#### Scenario: Public texts: A shop text is checked as a review is

- **WHEN** a seller saves a name or a tagline with a list of sizes, a phone number or a link
- **THEN** the list of sizes is accepted and the contact detail is refused
- **VERIFIED BY**: `contexts/shop/shop/internal/shop/text_test.go` `TestTheShopTextsUseTheSharedCheck`, `packages/go/pkg/textcheck/textcheck_test.go` `TestRefusedTexts`

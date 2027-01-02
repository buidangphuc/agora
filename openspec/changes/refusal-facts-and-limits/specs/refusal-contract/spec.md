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

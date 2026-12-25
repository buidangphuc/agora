## ADDED Requirements

### Requirement: The audit catalogue lists the refund decision

`payment.refund_resolve` SHALL be in the `WriteAuditEventRequest` comment, in `contracts/testdata/audit-catalogue.json` and in the constants of `packages/go/pkg/auditx`, and the header of the comment SHALL state the number of actions. The messages of `audit.proto` SHALL NOT change.

#### Scenario: Provider refund: the catalogue lists the refund decision
- **WHEN** the catalogue tests compare the comment, the shared list and the constants
- **THEN** all of them hold `payment.refund_resolve`, and a list without it is refused
- **VERIFIED BY**: `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

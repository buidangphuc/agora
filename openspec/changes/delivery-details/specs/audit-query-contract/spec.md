## ADDED Requirements

### Requirement: The audit catalogue lists the delivery view

`order.delivery_view` SHALL be in the `WriteAuditEventRequest` comment, in `contracts/testdata/audit-catalogue.json`, in the constants of `packages/go/pkg/auditx` and in the admin app with a Vietnamese label. The messages of `audit.proto` SHALL NOT change.

#### Scenario: Delivery details: The catalogue lists the delivery view

- **WHEN** the catalogue tests compare the comment, the shared list and the constants
- **THEN** all of them hold `order.delivery_view`, the header states the number of actions, and a list without it is rejected
- **VERIFIED BY**: `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`, `contracts/platform/audit/v1/auditquery_roundtrip_test.go` `TestWriteAuditEventRequest_Comment_Scenarios_NamingRuleCatalogueAndAdminPathWording`

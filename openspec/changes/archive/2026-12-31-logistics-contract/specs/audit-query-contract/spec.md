## MODIFIED Requirements

### Requirement: The audit catalogue lists the voucher deletion

The `WriteAuditEventRequest` comment, `contracts/testdata/audit-catalogue.json` and the constants of `auditx` SHALL hold `voucher.delete`, the 35th action, and the admin app SHALL have a Vietnamese label for it. The messages, fields and service of `audit.proto` SHALL NOT change.

#### Scenario: Voucher delete: The catalogue lists the deletion
- **WHEN** the catalogue tests compare the comment, the shared list and the constants
- **THEN** the header states the number of actions and all of them hold `voucher.delete`, and a comment without one of the actions is rejected
- **VERIFIED BY**: `contracts/platform/audit/v1/auditquery_roundtrip_test.go` `TestWriteAuditEventRequest_Comment_Scenarios_NamingRuleCatalogueAndAdminPathWording`, `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

#### Scenario: Voucher delete: Audit stores the event
- **WHEN** `promotion` writes a `voucher.delete` event with the code and `used`, whether a reservation pointed to the voucher
- **THEN** `audit` accepts it and returns it for that code
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/producers_contract_test.go` `TestAuditAcceptsPromotionVoucherEvents`

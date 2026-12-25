## MODIFIED Requirements

### Requirement: The audit catalogue lists the payout resolve

The `WriteAuditEventRequest` comment in `platform/audit/v1/audit.proto` SHALL carry the header "Action catalogue (31)" and list `payment.resolve_payout` together with every other action of `contracts/testdata/audit-catalogue.json`. The messages, fields and service of `audit.proto` SHALL NOT change.

#### Scenario: Payout queue: The catalogue lists payment.resolve_payout
- **WHEN** the catalogue test reads the `WriteAuditEventRequest` comment
- **THEN** it contains "Action catalogue (31)" and `payment.resolve_payout`
- **VERIFIED BY**: `contracts/gaps_contract_docs_test.go` `TestAuditCatalogueListsThePayoutResolve`

#### Scenario: Payout queue: A catalogue without the payout resolve is rejected
- **WHEN** the catalogue helper runs against a fixture comment that lacks `payment.resolve_payout`
- **THEN** the helper reports the missing action
- **VERIFIED BY**: `contracts/gaps_contract_docs_test.go` `TestAuditCatalogueListsThePayoutResolve`

#### Scenario: Referral review: The catalogue lists the reward decision
- **WHEN** the catalogue test compares the comment, the shared list and the constants
- **THEN** all of them hold `referral.reward_resolve` and the target type `referral_reward`, and a catalogue without them is refused
- **VERIFIED BY**: `contracts/platform/referral/v1/review_contract_test.go` `TestTheReviewContract`, `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

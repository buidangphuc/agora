## ADDED Requirements

### Requirement: Monetization contract stays wire compatible

The contract SHALL pass `buf lint` and `buf breaking` against `origin/main`, and a change of a field or enum number added for monetization SHALL be rejected.

#### Scenario: Renumbering is rejected
- **WHEN** a scratch copy of the proto module renumbers one new field or enum value and `buf breaking` runs against the real module
- **THEN** it fails and names the changed element, for at least `items_subtotal`, `COMMISSION`, `ChargeSellerFeeRequest.amount`, `term_days`, `impression_token` and `PAUSED_BUDGET`
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `renumbering items_subtotal`, `renumbering COMMISSION`, `renumbering ChargeSellerFeeRequest.amount`, `renumbering term_days`, `renumbering impression_token`, `renumbering PAUSED_BUDGET`

#### Scenario: Lint and breaking check pass
- **WHEN** `buf lint` and `buf breaking --against '.git#branch=origin/main'` (FILE) run in `platform-core/packages/proto`
- **THEN** both exit 0
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

## REMOVED Requirements

### Requirement: Consumer copies stay identical

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Monetization contract stays wire compatible".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.

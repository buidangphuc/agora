## ADDED Requirements

### Requirement: Listing stock contract stays wire compatible

The contract SHALL pass `buf lint` and `buf breaking` against `origin/main`, and a change of a field or enum number added for listing stock SHALL be rejected.

#### Scenario: Renumbering is rejected
- **WHEN** `LISTING_STATUS_DELETED` is changed to a number other than 7, or `listing_ids`, `listing_id`, `stock` or `listings` to another field number
- **THEN** the script or the compat tests fail
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `renumbering DELETED`, `renumbering listing_ids`, `renumbering ListingStock.listing_id`, `renumbering ListingStock.stock`, `renumbering listings`

#### Scenario: Lint and breaking check pass
- **WHEN** `make proto` runs in platform-core
- **THEN** `buf lint` and `buf breaking` against `origin/main` exit 0
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

## REMOVED Requirements

### Requirement: Consumer copies stay identical

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Listing stock contract stays wire compatible".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.

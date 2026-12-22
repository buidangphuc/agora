## ADDED Requirements

### Requirement: Event consumers generate ReviewHidden

team-engagement and team-analytics SHALL compile with the code they generate for `events.proto`.

#### Scenario: Hardening contract: Generated ReviewHidden type exists in consumers
- **WHEN** `buf generate` has run in team-engagement and team-analytics
- **THEN** each repo's generated Go package exposes type `ReviewHidden` with getters `GetReviewId`, `GetListingId`, `GetHiddenAt`, and `go build ./...` exits 0
- **VERIFIED BY**: platform-core `packages/proto/pah_contract_test.sh` (runs `buf generate` itself in both repos, greps the generated code, runs `go build`)

## REMOVED Requirements

### Requirement: Consumer copies stay byte-identical

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Event consumers generate ReviewHidden".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.

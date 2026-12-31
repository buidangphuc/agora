## ADDED Requirements

### Requirement: Sponsored slots read the typed placement

`ListSponsoredSlots` SHALL use `ad_placement` when it is set and `placement` otherwise, and SHALL answer `INVALID_ARGUMENT` for an unknown `ad_placement`.

#### Scenario: Flash refusal: The typed placement of sponsored slots wins
- **WHEN** a caller lists sponsored slots with `ad_placement` set, with or without another `placement`
- **THEN** the slots are those of `ad_placement`, and an unknown value is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_placement_test.go` `TestListSponsoredSlotsReadsTheTypedPlacement`

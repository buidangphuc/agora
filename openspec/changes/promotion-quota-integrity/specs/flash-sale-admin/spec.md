## ADDED Requirements

### Requirement: A cancelled campaign reads as not active

Every active-campaign read SHALL exclude a campaign whose `cancelled_at` is set: the store queries behind `GetActiveFlashSale`, `ListActiveCampaigns` and the listing-price lookup, and the in-memory store fake. `GetActiveFlashSale` for a listing whose only campaign in window is cancelled SHALL return `active=false`. If a listing has a cancelled and a non-cancelled campaign in window, the non-cancelled one SHALL be returned. Holds taken before the cancel SHALL still commit and release, and `ReserveFlashSaleStock` SHALL keep returning `not_active`. These reads need no principal, as today.

#### Scenario: Cancel removes the campaign from the active read
- **WHEN** an admin cancels an active campaign and anyone calls `GetActiveFlashSale` for its listing
- **THEN** the response has `active=false`
- **VERIFIED BY**: team-promotion `internal/flashsale` `TestCancelledCampaignNotActive`; platform-e2e `features/promo/promotion_admin_campaigns.feature` `Cancelling an active campaign keeps held and sold units`

#### Scenario: Cancelled campaigns are not listed as active
- **WHEN** one active and one cancelled campaign are in window and `ListActiveCampaigns` is called
- **THEN** only the active campaign is returned
- **VERIFIED BY**: team-promotion `internal/flashsale` `TestListActiveExcludesCancelled`; Postgres `team-promotion/internal/store` `TestActiveQueriesExcludeCancelled`

#### Scenario: A non-cancelled campaign on the same listing is still returned
- **WHEN** a listing has a cancelled and an active campaign in window
- **THEN** `GetActiveFlashSale` returns the active one
- **VERIFIED BY**: team-promotion `internal/flashsale` `TestCancelledAndActiveSameListing`

#### Scenario: A hold taken before the cancel still settles
- **WHEN** a campaign is cancelled with one held unit, then `CommitFlashSaleStock` is called for the hold
- **THEN** the commit succeeds and `stock_sold` increases by 1 while `GetActiveFlashSale` stays `active=false`
- **VERIFIED BY**: team-promotion `internal/flashsale` `TestCancelKeepsHoldsCommittable`

#### Scenario: Reserve on a cancelled campaign stays refused
- **WHEN** `ReserveFlashSaleStock` is called for a cancelled campaign
- **THEN** it returns reserved=false with reason `not_active`
- **VERIFIED BY**: team-promotion `internal/store` `TestCancelRacesReserve`

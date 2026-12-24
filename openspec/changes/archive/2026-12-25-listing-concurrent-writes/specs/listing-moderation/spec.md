## ADDED Requirements

### Requirement: An admin edit never overwrites a newer status

`UpdateListing` on the admin path SHALL apply only if the listing's status and `updated_at` are unchanged since the service
loaded it. Otherwise it SHALL return `FAILED_PRECONDITION`, leave the listing unchanged and write no `ListingChanged` event.

#### Scenario: Moderation: An admin edit that races a ban or a hold keeps the locked status
- **GIVEN** an admin edit has loaded a `published` listing and is writing its audit event
- **WHEN** the listing is banned, and in a second case held with all listings of its seller, before the edit is stored
- **THEN** the edit is rejected with `FailedPrecondition`, the stored status stays `banned` or `held`, and no `ListingChanged` with status published is written for the edit
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/listing_moderation_pg_test.go` `TestAdminUpdateRacingABanOrASellerHoldKeepsTheLockedStatus_Postgres`

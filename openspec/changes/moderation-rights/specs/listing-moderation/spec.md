## ADDED Requirements

### Requirement: An edit never overwrites a newer status

`UpdateListing` SHALL apply only if the listing's status and `updated_at` are unchanged since the service loaded it. Otherwise it SHALL return `FAILED_PRECONDITION`, leave the listing unchanged and write no `ListingChanged` event.

#### Scenario: Moderation: An owner edit that races a ban or a hold keeps the locked status
- **GIVEN** an owner edit has loaded a `published` listing and is screening it
- **WHEN** the listing is banned, and in a second case held with all listings of its seller, before the edit is stored
- **THEN** the edit is rejected with `FailedPrecondition`, the stored status stays `banned` or `held`, and no `ListingChanged` with status published is written for the edit
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/listing_moderation_pg_test.go` `TestOwnerUpdateRacingABanOrASellerHoldKeepsTheLockedStatus_Postgres`

## REMOVED Requirements

### Requirement: An admin edit never overwrites a newer status
**Reason**: There is no admin path of `UpdateListing` any more.
**Migration**: See "An edit never overwrites a newer status".

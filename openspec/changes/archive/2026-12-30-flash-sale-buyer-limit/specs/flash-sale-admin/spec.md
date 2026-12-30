## ADDED Requirements

### Requirement: A campaign is created and edited with a limit per buyer

`CreateCampaign` and `UpdateCampaign` SHALL store `per_buyer_limit`, refuse a negative one with `INVALID_ARGUMENT` naming the field, and treat 0 as no limit. The limit SHALL be part of the payload that an idempotency key is bound to. The admin create form, the edit form and the campaign details SHALL show it.

#### Scenario: Flash buyer limit: The limit is stored and edited
- **WHEN** an admin creates a scheduled campaign with limit 2 and edits it to 3
- **THEN** both answers and the list carry the limit that was sent last
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/flash_buyer_limit_test.go` `TestTheLimitIsStoredAndEdited`

#### Scenario: Flash buyer limit: A negative limit is refused
- **WHEN** a campaign is created or edited with `per_buyer_limit` -1
- **THEN** the call returns `INVALID_ARGUMENT` naming `per_buyer_limit` and nothing changes
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/flash_buyer_limit_test.go` `TestANegativeLimitIsRefused`

#### Scenario: Flash buyer limit: The same key with another limit is a mismatch
- **WHEN** an admin repeats a create with the same idempotency key and another limit
- **THEN** the call returns `ALREADY_EXISTS`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/flash_buyer_limit_test.go` `TestTheSameKeyWithAnotherLimitIsAMismatch`

#### Scenario: Flash buyer limit: The admin form sends the limit
- **WHEN** an admin leaves the limit empty, types 2, or types 0
- **THEN** the form sends 0, sends 2, or shows an inline error and sends nothing
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/campaignLimit.test.ts` `an empty limit means none, a whole number above 0 is sent, anything else is refused`

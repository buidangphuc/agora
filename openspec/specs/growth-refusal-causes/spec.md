# growth-refusal-causes Specification

## Purpose
Defines the refusal reasons, limits and codes of vouchers, flash sales, ads, seller plans and referrals.

## Requirements

### Requirement: Each refusal cause of promotion has its own reason

Every refusal of a voucher, a flash sale, an ad campaign or a subscription that a user can hit SHALL carry `google.rpc.ErrorInfo` of the domain `promotion.platform` with a reason of its own, with the limit as metadata where the rule has one.

#### Scenario: Refusal causes: Each voucher term has its own reason
- **WHEN** a seller creates a voucher with a taken code or one wrong term
- **THEN** the refusal carries the reason of that cause, and the maximum where one exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestEachVoucherCauseHasItsOwnReason`

#### Scenario: Refusal causes: A voucher update names its cause
- **WHEN** staff change the quota or the end date in a way that is not allowed
- **THEN** the refusal names that cause, with the stored quota and the used count for a lower quota
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAVoucherUpdateRefusalNamesItsCause`

#### Scenario: Refusal causes: A save names its cause
- **WHEN** a buyer saves an own bound voucher or a 101st voucher
- **THEN** the reasons are `VOUCHER_BOUND_TO_YOU` and `VOUCHER_SAVE_LIMIT` with `limit` 100
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestTheSaveLimitAndAnOwnVoucherNameTheirCause`

#### Scenario: Refusal causes: A deletion names its cause
- **WHEN** staff delete a running voucher, a bound one and one of a shop
- **THEN** the reasons are `VOUCHER_STILL_RUNNING`, `VOUCHER_BOUND` and `VOUCHER_OF_SHOP` for a shop voucher
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAVoucherThatCannotBeDeletedNamesItsCause`

#### Scenario: Refusal causes: Each flash sale term has its own reason
- **WHEN** a seller creates a campaign with one wrong term
- **THEN** the call is `INVALID_ARGUMENT` with the reason of that term, and `listing_price` when the sale price is not below it
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestEachFlashSaleCauseHasItsOwnReason`

#### Scenario: Refusal causes: A campaign state names its cause
- **WHEN** staff reuse an idempotency key with other terms or change an active campaign
- **THEN** the reasons are `CAMPAIGN_KEY_TAKEN` and `CAMPAIGN_NOT_SCHEDULED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAFlashSaleStateRefusalNamesItsCause`

#### Scenario: Refusal causes: An ad state names its cause
- **WHEN** a seller pauses an ended campaign or resumes one whose budget does not pay a click
- **THEN** the reasons are `AD_CAMPAIGN_ENDED` and `AD_BUDGET_SPENT` with budget, spent and bid
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAnAdStateRefusalNamesItsCause`

#### Scenario: Refusal causes: A raced quota change reports the stored quota
- **WHEN** another change raises the quota before a lower one is saved
- **THEN** `VOUCHER_QUOTA_BELOW_CURRENT` carries the quota that is stored now
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAQuotaRaisedMeanwhileIsTheOneReported`

### Requirement: A flash sale variant belongs to the listing

`CreateCampaign` SHALL accept a `variant_id`, after trimming, only when it is a variant of the listing, and SHALL refuse any other with `INVALID_ARGUMENT` and the reason `FLASH_SALE_VARIANT_UNKNOWN`.

#### Scenario: Refusal causes: A flash sale takes a variant of its listing only
- **WHEN** a seller creates a campaign with a variant of the listing, and one with a variant of another listing
- **THEN** the first is stored with the trimmed id and the second is refused with `FLASH_SALE_VARIANT_UNKNOWN`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAFlashSaleTakesAVariantOfItsListingOnly`

### Requirement: The limits that a form needs are sent

`ListMyAdCampaigns` SHALL send the lowest and highest bid and the highest budget that `CreateAdCampaign` applies, each refusal of an amount SHALL carry its limit, and a voucher preview below the minimum spend SHALL send `min_spend`.

#### Scenario: Refusal causes: Ad limits are sent and refused one by one
- **WHEN** a seller reads the campaigns and sends an amount outside one limit
- **THEN** the list holds the three limits and each refusal has its own reason with that limit
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestEachAdLimitHasItsOwnReasonAndTheListSendsTheLimits`

#### Scenario: Refusal causes: A preview below the minimum says the minimum
- **WHEN** a buyer previews a voucher with a cart below its minimum spend
- **THEN** the answer is `BELOW_MIN_SPEND` with `min_spend`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestAPreviewBelowTheMinimumSpendSaysTheMinimum`

### Requirement: Voucher codes and statuses keep their form

A voucher code SHALL be 3 to 32 letters A-Z or digits after trimming and upper-casing, refused with `VOUCHER_CODE_INVALID` otherwise, and the table SHALL refuse any other code. The status columns of promotion SHALL accept only the statuses that the service writes.

#### Scenario: Refusal causes: A voucher code is letters and digits
- **WHEN** a seller creates a voucher with a short, long or punctuated code
- **THEN** the call is refused with `min_length` and `max_length`, and a trimmed lower-case code is stored upper-case
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/refusal_causes_test.go` `TestVoucherCodeIsLettersAndDigitsOfThreeTo32`

#### Scenario: Refusal causes: The table keeps the code form
- **WHEN** a row with another code is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/status_checks_pg_test.go` `TestTheVoucherTableKeepsOnlyCodesOfLettersAndDigits`

#### Scenario: Refusal causes: Old rows are cleaned before the checks
- **WHEN** the migration runs on codes with punctuation, twins, a short and a long code and unknown statuses
- **THEN** a unique cleaned code keeps that form, every other bad code becomes `V` and a hash, and each status becomes an allowed one
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/migration_test.go` `TestTheCodeAndStatusMigrationCleansOldRows`

#### Scenario: Refusal causes: The status checks follow the Go lists
- **WHEN** the migrations are applied
- **THEN** each status CHECK allows exactly the Go list
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/status_checks_pg_test.go` `TestTheStatusColumnsKeepOnlyTheStatusesOfTheGoLists`

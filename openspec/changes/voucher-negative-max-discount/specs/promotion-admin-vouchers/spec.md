## MODIFIED Requirements

### Requirement: CreateVoucher refuses invalid terms

`CreateVoucher` SHALL return `INVALID_ARGUMENT` naming the field, before the duplicate-code check and before any audit append, when: `quota` is negative; `discount_type` is unspecified; `discount_value` is zero or negative; `discount_type` is percent and `discount_value` is outside 1..100; `ends_at` is before or equal to `starts_at`; `min_spend` is negative; or `max_discount` is negative. These checks apply to both PLATFORM and SHOP scope. Existing refusals (blank code, `per_user_limit` outside 0..1000, duplicate code) and the authorisation rule are unchanged, and authorisation SHALL run before these checks. `UpdateVoucher` already refuses a quota below `used`, an `ends_at` not after `starts_at` and an unchanged call, and sets no other term, so it is unchanged.

#### Scenario: Negative quota is refused
- **WHEN** an admin calls `CreateVoucher` with `quota = -1`, and again with 0 and with 1
- **THEN** the first fails `INVALID_ARGUMENT` naming `quota` and writes no row and no audit entry; 0 (unlimited) and 1 are created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNegativeQuota`

#### Scenario: Percent outside 1 to 100 is refused
- **WHEN** an admin creates a percent voucher with `discount_value` 0, 101, then 1 and 100
- **THEN** 0 and 101 fail `INVALID_ARGUMENT` and create nothing; 1 and 100 are created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherPercentBounds`

#### Scenario: Unspecified discount type is refused
- **WHEN** an admin calls `CreateVoucher` with `discount_type` unspecified
- **THEN** the call fails `INVALID_ARGUMENT` naming `discount_type` and creates nothing
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesUnspecifiedDiscountType`

#### Scenario: End not after start is refused
- **WHEN** an admin calls `CreateVoucher` with `ends_at` one second before `starts_at`, with `ends_at` equal to `starts_at`, and with `ends_at` one second after
- **THEN** the first two fail `INVALID_ARGUMENT` naming `ends_at` and create nothing; the third is created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherEndsNotAfterStartsRefused`

#### Scenario: Non-positive discount value is refused
- **WHEN** an admin calls `CreateVoucher` with a fixed discount and `discount_value` 0, then -1, then 1
- **THEN** 0 and -1 fail `INVALID_ARGUMENT` naming `discount_value` and create nothing; 1 is created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNonPositiveDiscountValue`

#### Scenario: Negative minimum spend is refused
- **WHEN** an admin calls `CreateVoucher` with `min_spend = -1`, and again with 0
- **THEN** the first fails `INVALID_ARGUMENT` naming `min_spend`; 0 is created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNegativeMinSpend`

#### Scenario: Negative maximum discount is refused
- **WHEN** an admin calls `CreateVoucher` with `max_discount = -1`, and again with 0 and with 1
- **THEN** the first fails `INVALID_ARGUMENT` naming `max_discount` and writes no row, no event and no audit entry; 0 (uncapped) and 1 are created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNegativeMaxDiscount`

#### Scenario: A buyer gets PermissionDenied before validation
- **WHEN** a principal without `listing.write` or admin scope calls `CreateVoucher` with `quota = -1`
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestPerUserFieldsKeepAuthz`

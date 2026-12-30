## MODIFIED Requirements

### Requirement: Promotion gains voucher kind, user-bound fields and ListMyVouchers

`platform/promotion/v1/promotion.proto` SHALL define `enum VoucherKind {VOUCHER_KIND_UNSPECIFIED=0, VOUCHER_KIND_STANDARD=1, VOUCHER_KIND_NEW_USER=2}`. `Voucher` SHALL gain `owner_user_id=15` (string), `kind=16` (`VoucherKind`), `per_user_limit=17` (int32), `new_user_only=18` (bool) with fields 1-14 unchanged. `CreateVoucherRequest` SHALL gain `per_user_limit=10` (int32) and `new_user_only=11` (bool); `UpdateVoucherRequest` SHALL gain `optional int32 per_user_limit=4` and `optional bool new_user_only=5`; existing fields unchanged. `VoucherService` SHALL gain `ListMyVouchers(ListMyVouchersRequest) returns (ListMyVouchersResponse)` with `ListMyVouchersRequest {}` (no fields) and `ListMyVouchersResponse {vouchers=1 (repeated Voucher)}`. The comments SHALL state: `ListMyVouchers` principal is the signed-in buyer, returns only that buyer's own active unexpired user-bound vouchers, and the buyer id is never a request field; `owner_user_id` and `kind` are server-owned and not settable through Create or Update; `per_user_limit` 0 means global quota only; `ValidateAndReserve` refuses a user-bound voucher for any other buyer or after its single use with `valid=false` and refusal `VOUCHER_REFUSAL_NOT_ELIGIBLE`, refuses per-user exhaustion with `valid=false` and refusal `VOUCHER_REFUSAL_PER_USER_LIMIT`, and refuses `new_user_only` when the buyer has a completed order with `valid=false` and refusal `VOUCHER_REFUSAL_NOT_ELIGIBLE`; only an unavailable eligibility check answers gRPC `UNAVAILABLE`.

#### Scenario: Q7 referral welcome contract: VoucherKind has fixed names and numbers
- **WHEN** the descriptor test reads `VoucherKind`
- **THEN** the values are exactly `VOUCHER_KIND_UNSPECIFIED=0`, `VOUCHER_KIND_STANDARD=1`, `VOUCHER_KIND_NEW_USER=2`
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Voucher user-bound fields have fixed numbers
- **WHEN** the descriptor test reads `Voucher`, `CreateVoucherRequest` and `UpdateVoucherRequest`
- **THEN** `Voucher` 15-18, `CreateVoucherRequest` 10-11 and `UpdateVoucherRequest` 4-5 are exactly as listed (Update fields are proto3 optional), and all previously existing fields keep name and number
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: ListMyVouchers exists on VoucherService
- **WHEN** the descriptor test reads `VoucherService`
- **THEN** it lists every existing RPC unchanged plus `ListMyVouchers` with request `ListMyVouchersRequest` (zero fields) and response `ListMyVouchersResponse` (`vouchers`=1 repeated `Voucher`)
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Voucher with user-bound fields round-trips
- **WHEN** a `Voucher` with `owner_user_id` set, `kind` NEW_USER, `per_user_limit` 1 and `new_user_only` true is serialised and parsed, and a `Voucher` with none of fields 15-18 is serialised and parsed
- **THEN** the first parses back equal and the second parses back with all four unset (empty owner, zero limit)
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Old readers skip the voucher additions and tolerate an unknown kind
- **WHEN** `Voucher` bytes carrying fields 15-18 are parsed with a schema knowing only 1-14, and bytes with `kind` varint 99 are parsed with the new schema
- **THEN** the first parses with fields 1-14 intact and 15-18 skipped, the second parses with stored enum number 99
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Update distinguishes unset from zero
- **WHEN** an `UpdateVoucherRequest` with `per_user_limit` explicitly 0 and `new_user_only` explicitly false is serialised, and one with both unset is serialised
- **THEN** the first carries both fields on the wire with zero values and the second carries neither, so a consumer can tell clear from untouched
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: ListMyVouchers authz and scope are documented
- **WHEN** a reader opens the `ListMyVouchers` comment to learn whose vouchers it returns
- **THEN** it contains "signed-in buyer", "own", "active", "unexpired" and "never a request field"
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Server-owned voucher fields are documented
- **WHEN** a reader opens the comments of `Voucher.owner_user_id`, `Voucher.kind` and `CreateVoucherRequest`
- **THEN** they contain "server-owned" and state that Create and Update cannot set them, so no caller can mint a bound voucher
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Voucher refusal reasons are documented
- **WHEN** a reader opens the `ValidateAndReserve` comment
- **THEN** it contains `VOUCHER_REFUSAL_NOT_ELIGIBLE`, `VOUCHER_REFUSAL_PER_USER_LIMIT`, "valid=false", `UNAVAILABLE`, "any other buyer", "single use" and "completed order"
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Missing server-owned note is caught
- **WHEN** the comment helper runs against a fixture `owner_user_id` comment lacking "server-owned"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

## MODIFIED Requirements

### Requirement: The manual redeem form explains the 7-day rule

The redeem form on `/account/referral` SHALL state the rule and SHALL surface a `FAILED_PRECONDITION` refusal in Vietnamese.

#### Scenario: S22 Rule text shown
- **WHEN** a signed-in buyer opens the page
- **THEN** the system SHALL render under the redeem field "Chỉ nhập được trong 7 ngày đầu và khi bạn chưa có đơn hoàn thành."
- **VERIFIED BY**: `team-frontend/src/app/(shop)/account/referral/page.test.tsx` `S22 shows the 7-day rule under the redeem field`

#### Scenario: S23 Redeem refused (error)
- **WHEN** `RedeemReferral` fails with `FAILED_PRECONDITION` (account older than 7 days, completed order, second redeem or own code)
- **THEN** the system SHALL show the server's Vietnamese message in the error toast and under the field
- **AND** when that message is empty the system SHALL show "Không thể nhập mã: tài khoản đã quá 7 ngày, đã có đơn hoàn thành, đã nhập mã hoặc mã là của chính bạn."
- **VERIFIED BY**: `team-frontend/src/features/account/referral/RedeemReferralForm.test.tsx` `S23 shows the refusal in the error toast and under the field`, `team-referral/internal/rpc/summary_test.go` `TestRedeemRefusalsAreFailedPreconditionWithVietnameseMessages`

#### Scenario: S24 Redeem accepted
- **WHEN** `RedeemReferral` succeeds
- **THEN** the system SHALL show the toast "Đã ghi nhận mã giới thiệu.", clear the field and fire `trackEcommerce("referral_redeem")` once

#### Scenario: S25 Guest cannot redeem (permission)
- **WHEN** a guest session submits `redeemReferralAction`
- **THEN** the system SHALL show the error text of the action, the generic Vietnamese message, as an error toast and keep the field value
- **VERIFIED BY**: `team-frontend/src/features/account/referral/RedeemReferralForm.test.tsx` `S25 a guest refusal toasts the gateway message and keeps the field value`

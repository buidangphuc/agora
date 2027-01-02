## MODIFIED Requirements

### Requirement: The referral page creates and copies an invite link

The `/account/referral` page SHALL offer "Chia sẻ link mời", which calls `SharingService.CreateShareLink` with
`target_type="referral"`, `target_id=<the buyer's own code>` and `utm={utm_source: "referral", utm_medium: "invite"}`
and copies `<origin>/s/<shortCode>` to the clipboard.

#### Scenario: S1 Buyer copies the invite link
- **WHEN** a signed-in buyer with a referral code taps "Chia sẻ link mời"
- **THEN** the system SHALL call `CreateShareLink("referral", <code>, {utm_source: "referral", utm_medium: "invite"})` once
- **AND** the system SHALL show the toast "Đã sao chép link mời."
- **AND** the clipboard SHALL hold `<origin>/s/<shortCode>` with the short code returned by the call
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S1 copies <origin>/s/<shortCode> and toasts Đã sao chép link mời.`, `apps/buyer/src/features/account/referral/actions.test.ts` `S1 creates the share link for the caller's own code with referral utm`, `apps/buyer/src/lib/gateway/sharing.contract.test.ts` `createShareLink round trip`, `contexts/growth/referral/internal/rpc/sharing_referral_target_test.go` `TestSharingHandlerReferralTargetRoundTrip_OverGRPC`, `contexts/growth/referral/internal/store/sharelinks_pg_test.go` `TestPostgresCreateResolveAcrossInstances`

#### Scenario: S2 Buyer has no code yet (boundary)
- **WHEN** a signed-in buyer without a referral code opens the page
- **THEN** the system SHALL render "Chia sẻ link mời" disabled and offer no button that creates a code
- **AND** the system SHALL call no `CreateShareLink`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S2 renders the invite button disabled and offers no generate-code when there is no code`

#### Scenario: S3 Share link creation fails (error)
- **WHEN** `CreateShareLink` fails with an error
- **THEN** the system SHALL show the message in place "Không tạo được link mời. Vui lòng thử lại." and leave the clipboard unchanged
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/actions.test.ts` `S3 resolves with the Vietnamese failure message when CreateShareLink fails`

#### Scenario: S4 Guest is sent to login (permission)
- **WHEN** a guest opens `/account/referral`
- **THEN** the system SHALL redirect to the login page with `returnUrl=/account/referral` and render no code, link or totals
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S4 redirects a guest to login and renders no code, link or totals`

### Requirement: The manual redeem form explains the 7-day rule

The redeem form on `/account/referral` SHALL state the rule and SHALL surface a `FAILED_PRECONDITION` refusal in Vietnamese.

#### Scenario: S22 Rule text shown
- **WHEN** a signed-in buyer opens the page
- **THEN** the system SHALL render under the redeem field "Chỉ nhập được trong N ngày đầu và khi bạn chưa có đơn hoàn thành.", with N from `redeem_max_account_age_seconds`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S22 shows the 7-day rule under the redeem field`

#### Scenario: S23 Redeem refused (error)
- **WHEN** `RedeemReferral` fails with `FAILED_PRECONDITION` (account older than 7 days, completed order, second redeem or own code)
- **THEN** the system SHALL show the Vietnamese text of the refusal reason in the message in place and under the field, never the server's message
- **AND** when the refusal has no known reason the system SHALL show "Không thể nhập mã: tài khoản không còn mới, đã có đơn hoàn thành, đã nhập mã hoặc mã là của chính bạn."
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `S23 shows the refusal in the error toast and under the field`, `contexts/growth/referral/internal/rpc/summary_test.go` `TestRedeemRefusalsAreFailedPreconditionWithAReason`

#### Scenario: S24 Redeem accepted
- **WHEN** `RedeemReferral` succeeds
- **THEN** the system SHALL show the toast "Đã ghi nhận mã giới thiệu.", clear the field and fire `trackEcommerce("referral_redeem")` once
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `S24 an accepted code toasts Đã ghi nhận mã giới thiệu., clears the field and tracks once`, `contexts/growth/referral/internal/referral/referral_test.go` `TestRedeemAttributesWithoutCredit`, `contexts/growth/referral/internal/rpc/referral_test.go` `TestHandlerScopesToPrincipal`, `apps/buyer/src/lib/gateway/referral.contract.test.ts` `redeemReferral then getMyReferral`, `contexts/growth/referral/internal/store/store_test.go` `TestPostgresRedeemTwiceIsAlreadyRedeemed`, `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestPostgresRedeemAfterACompletedOrderIsRefusedAndWritesNothing`

#### Scenario: S25 Guest cannot redeem (permission)
- **WHEN** a guest session submits `redeemReferralAction`
- **THEN** the system SHALL show the error text of the action, the generic Vietnamese message, as a message in place and keep the field value
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `S25 a guest refusal toasts the gateway message and keeps the field value`

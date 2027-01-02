# frontend-referral-invite Specification

## Purpose
Lets a buyer share an invite link, carries the referral code through to registration, and shows the rewards in xu.

## Requirements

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

### Requirement: The short-link resolver keeps utm and sets the referral cookie

`GET /s/<code>` SHALL resolve the link with `SharingService.ResolveShareLink` and answer a 307 redirect whose query carries every
stored `utm_*` key. A `referral` link SHALL redirect to `/register?ref=<code>` and set the cookie `agora_ref`; no other target type sets it.

#### Scenario: S5 Referral link redirects to register with attribution
- **WHEN** a visitor opens `/s/<shortCode>` for a `referral` link with code `ABC123` and utm `{utm_source: "referral", utm_medium: "invite"}`
- **THEN** the system SHALL answer 307 with Location `/register?ref=ABC123&utm_medium=invite&utm_source=referral` (utm keys sorted)
- **AND** the response SHALL set `agora_ref=ABC123` with `HttpOnly`, `SameSite=Lax`, `Path=/`, `Max-Age=604800` and `Secure` per `isSecureRequest`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S5 referral link redirects to register with sorted utm and sets agora_ref`, `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S5 marks the cookie Secure behind an https proxy`

#### Scenario: S6 Listing and shop links keep utm and set no cookie
- **WHEN** a visitor opens `/s/<shortCode>` for a `listing` link with utm `{utm_source: "share"}`
- **THEN** the system SHALL answer 307 with Location `/listing/<id>?utm_source=share` and no `agora_ref` Set-Cookie
- **AND** a `shop` or `seller` link SHALL redirect to `/shop/<id>` with its utm kept and no `agora_ref`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S6 listing link keeps utm and sets no cookie`, `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S6 shop and seller links redirect to /shop/<id> with utm and no cookie`

#### Scenario: S7 Unknown short code (error)
- **WHEN** a visitor opens `/s/<code>` and `ResolveShareLink` fails or returns no link
- **THEN** the system SHALL answer 307 with Location `/` and set no cookie
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S7 redirects to / when the short code does not resolve`

#### Scenario: S8 Unknown target type (error)
- **WHEN** the resolved link has a target type other than `listing`, `shop`, `seller` or `referral`
- **THEN** the system SHALL answer 307 with Location `/`, no utm and no cookie
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S8 unknown target type redirects to / with no utm and no cookie`

#### Scenario: S9a Non-utm key dropped (boundary)
- **WHEN** the stored utm contains a key not starting with `utm_`
- **THEN** the system SHALL answer 307 with a Location that omits that key and keeps the `utm_*` keys
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S9a drops non-utm keys and keeps utm_* keys`

#### Scenario: S9b Unsafe referral id (error, permission)
- **WHEN** a `referral` link's target id does not match `^[A-Za-z0-9_-]{1,32}$`
- **THEN** the system SHALL answer 307 with Location `/` and set no cookie
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/s/[code]/route.test.ts` `S9b referral id that %s redirects to / with no cookie`

### Requirement: Register sends the referral code from the link or the cookie

`/register` SHALL pass `?ref` to the form, and `registerAction` SHALL send `referral_code` in `AuthService.Register` using, in order,
the `ref` form field then the `agora_ref` cookie, each only when it matches `^[A-Za-z0-9_-]{1,32}$`. A successful register SHALL delete `agora_ref`.
Registration SHALL never fail because of the referral code, and `returnUrl` SHALL still be honoured.

#### Scenario: S10 Register with ?ref
- **WHEN** a visitor on `/register?ref=ABC123` submits a valid phone number, address and password
- **THEN** the system SHALL call `Register` with `referral_code="ABC123"` and redirect to the safe `returnUrl` or `/`

#### Scenario: S11 Register with only the cookie, then cookie cleared
- **WHEN** a visitor with cookie `agora_ref=ABC123` and no `ref` field registers successfully
- **THEN** the system SHALL send `referral_code="ABC123"`
- **AND** the response SHALL delete `agora_ref` (Set-Cookie with `Max-Age=0`)
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S11 falls back to the cookie and deletes it after success`

#### Scenario: S12 Field wins over cookie (boundary)
- **WHEN** the form field `ref=NEW1` and the cookie `agora_ref=OLD1` are both present
- **THEN** the system SHALL send `referral_code="NEW1"`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S12 the field wins over the cookie`

#### Scenario: S13 Malformed code is ignored (error)
- **WHEN** the `ref` field is `bad code!` or longer than 32 characters and no valid cookie exists
- **THEN** the system SHALL send an empty `referral_code` and still register the user
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S13 a ref field that %s is ignored and register still succeeds`

#### Scenario: S14 Failed register keeps the cookie (error)
- **WHEN** `Register` fails with AlreadyExists
- **THEN** the system SHALL return "Số điện thoại đã được đăng ký." and SHALL NOT delete `agora_ref`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S14 a failed register returns the taken-phone error and keeps the cookie`

#### Scenario: S15 No code, no field
- **WHEN** a visitor with neither `ref` nor cookie registers
- **THEN** the system SHALL send an empty `referral_code` and issue no Set-Cookie for `agora_ref`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S15 no field and no cookie sends an empty code and touches no agora_ref cookie`

#### Scenario: S16 returnUrl still honoured
- **WHEN** `/register?returnUrl=/cart&ref=ABC123` is submitted successfully
- **THEN** the system SHALL redirect to `/cart` and send `referral_code="ABC123"`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S16 returnUrl is honoured together with ref`

### Requirement: Rewards are shown in xu with their status

`/account/referral` SHALL format reward amounts with `formatXu` (integer, vi-VN grouping, suffix " xu") and never with `formatMoney`.
It SHALL show `pending_xu` as "Xu đang chờ", `released_xu` as "Xu đã nhận", and list each reward with its status. A held reward SHALL read "Đang xem xét" without a reason and without an expected date.

#### Scenario: S17 Totals in xu
- **WHEN** `GetMyReferral` returns `pending_xu=10000` and `released_xu=20000`
- **THEN** the system SHALL render "Xu đang chờ" as `10.000 xu` and "Xu đã nhận" as `20.000 xu`, and the page SHALL contain no "đ" currency amount
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S17 renders pending and released totals in xu with no currency amount`, `contexts/growth/referral/internal/store/store_test.go` `TestMigrationsApplyAndPostgresRoundtrip`

#### Scenario: S18 Reward timeline statuses
- **WHEN** `ListReferralRewards` returns PENDING rewards (release_at set) and RELEASED rewards, and the inviter also has a VOID reward that the service omits from the list
- **THEN** the system SHALL show one row per listed reward: "Đang chờ" with "Dự kiến nhận: <release_at>" formatted dd/MM/yyyy in vi-VN and Asia/Ho_Chi_Minh for each PENDING reward, and "Đã nhận" for each RELEASED reward
- **AND** the VOID reward SHALL appear neither in the timeline nor in any total
- **VERIFIED BY**: `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestPostgresDailyCapDefersARewardAndVoidedRewardsAreNotListed`, `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S18 shows one status badge per listed reward with release date and no VOID row`

#### Scenario: S19 No rewards (boundary)
- **WHEN** `GetMyReferral` returns zero for both totals and the list is empty
- **THEN** the system SHALL render `0 xu` twice and the text "Chưa có phần thưởng nào."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S19 renders 0 xu twice and the empty text when nothing is earned`

#### Scenario: S20 Rewards read fails (error)
- **WHEN** `ListReferralRewards` fails
- **THEN** the system SHALL render the code and totals and an empty timeline with "Chưa có phần thưởng nào.", not an error page
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/referral.test.ts` `S20 returns an empty list when the read fails`

#### Scenario: S21 Totals are the caller's own (permission)
- **WHEN** buyer A is signed in
- **THEN** the system SHALL show only the totals and rewards returned for A's own session and call no RPC with another user id
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/summary_test.go` `TestSummaryScopedToPrincipal`, `contexts/growth/referral/internal/store/store_test.go` `TestMigrationsApplyAndPostgresRoundtrip`

#### Scenario: S26 A held reward is under review
- **WHEN** `ListReferralRewards` returns a reward with the status HELD and a past release date
- **THEN** the system SHALL show "Đang xem xét" on its row, with no expected date and no reason
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S26 shows a held reward as under review without a reason or a date`, `apps/buyer/src/lib/gateway/referral.test.ts` `S26 maps a held reward`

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

### Requirement: The referral page lists the shared links and deletes them

`/account/referral` SHALL have a section "Link đã chia sẻ" with the caller's share links: the kind of target in Vietnamese with a link to it, the short address, the clicks and the date, and a link to the next page. A link that is no invite SHALL offer "Xóa link", which asks in a dialog before the call. An invite SHALL offer no delete. A failed read SHALL show an error text in this section only.

#### Scenario: S27 The links are listed with their clicks
- **WHEN** the caller has a listing link with 4 clicks and an invite link
- **THEN** the system SHALL show both with target, short address and clicks, and "Xóa link" only on the first
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S27 lists the shared links and offers no delete for an invite`

#### Scenario: S28 A delete is confirmed first
- **WHEN** the caller opens "Xóa link", closes the dialog, opens it again and confirms
- **THEN** the system SHALL call the delete once, with that short code, and show "Đã xóa link."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S28 deletes a link only after the dialog is confirmed`

#### Scenario: S29 A refused delete reads in Vietnamese
- **WHEN** the delete is refused as unknown, as an invite, or fails
- **THEN** the system SHALL show a Vietnamese text for each and never a backend text
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/actions.test.ts` `S29 turns a refused delete into a Vietnamese text`

#### Scenario: S30 The links cannot be read
- **WHEN** `ListMyShareLinks` fails, or the caller has no link
- **THEN** the system SHALL show an error text or "Bạn chưa chia sẻ link nào." in the section, and the rest of the page
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S30 shows the rest of the page when the links cannot be read`

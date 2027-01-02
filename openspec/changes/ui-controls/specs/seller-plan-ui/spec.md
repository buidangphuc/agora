## MODIFIED Requirements

### Requirement: The plans page shows each plan's price per term and the seller's current plan with its period

`/seller/plans` SHALL read `ListPlans`, `GetMySubscription` and `GetEntitlements` through the gateway in parallel. Each plan card SHALL show `formatMoney(plan.price)` followed by `/ {term_days} ngày` (integer VND, never scaled), the benefits written from the `limits` of that plan, and, on the current plan only, the listing cap from the entitlement `limits`. The current plan SHALL be the tier of the seller's subscription, or FREE when `GetMySubscription` returns none. The current plan card SHALL carry the `Gói hiện tại` Tag and a disabled button; a paid current plan SHALL also show `Hết hạn ngày dd/MM/yyyy` from `current_period_end` and `Tự động gia hạn: Bật` or `Tắt` from `auto_renew`.

#### Scenario: Paid plan prices show as whole VND per term
- **WHEN** a seller opens `/seller/plans` and the catalog has PRO 199000 and PREMIUM 499000 with term_days 30
- **THEN** the PRO card shows `199.000đ/ 30 ngày` and the PREMIUM card shows `499.000đ/ 30 ngày` and no card shows a price above `499.000đ`
- **VERIFIED BY**: apps/seller `src/app/seller/plans/page.test.tsx` `renders prices per term in whole VND`

#### Scenario: Active PRO seller sees period end and renewal state
- **WHEN** a seller whose subscription is PRO with current_period_end 2026-12-13T10:00:00+07:00 and auto_renew true opens `/seller/plans`
- **THEN** the PRO card shows the `Gói hiện tại` Tag with a disabled button, the text `Hết hạn ngày 13/12/2026` and `Tự động gia hạn: Bật`
- **VERIFIED BY**: apps/seller `src/app/seller/plans/page.test.tsx` `shows period end and renewal for the current paid plan`

#### Scenario: FREE seller has no period
- **WHEN** a seller for whom `GetMySubscription` returns no subscription opens `/seller/plans`
- **THEN** the FREE card is the current plan with its caps (max_listings 10) and no `Hết hạn ngày` text is rendered anywhere
- **VERIFIED BY**: apps/seller `src/app/seller/plans/page.test.tsx` `treats a missing subscription as FREE`

#### Scenario: Subscription read failure disables the buttons
- **WHEN** `GetMySubscription` fails with UNAVAILABLE
- **THEN** the page lists the plans, shows an error Alert `Không tải được gói hiện tại. Thử lại sau.`, no card has the `Gói hiện tại` Tag and every subscribe and cancel button has `aria-disabled="true"`
- **VERIFIED BY**: apps/seller `src/app/seller/plans/page.test.tsx` `fails closed when the subscription cannot be read`

#### Scenario: Seller without the listing scope sees nothing
- **WHEN** a principal without `listing.write` requests `/seller/plans`
- **THEN** the page renders nothing and none of the three plan reads is issued; a request with no principal redirects to login
- **VERIFIED BY**: apps/seller `src/app/seller/restrictedGuard.test.tsx` `signed-in principal without listing.write is never redirected`, `no principal calls redirectGuestToLogin with the page's own path` (the `/seller/plans` case)

#### Scenario: Each card shows the benefits of its own plan
- **WHEN** a seller opens `/seller/plans`
- **THEN** each card lists the benefits of its own plan
- **VERIFIED BY**: `apps/seller/src/app/seller/plans/page.test.tsx` `lists the benefits of each plan on its own card`

### Requirement: Subscribing states the charge and handles the server refusal

Choosing a non-current plan SHALL open a confirm dialog before any write. The dialog SHALL state the plan price per term and that it is debited from the wallet balance, held money included. For a plan above the current tier it SHALL read `Nâng cấp có hiệu lực ngay, tính đủ giá gói mới, không hoàn tiền phần còn lại, chu kỳ 30 ngày mới.`; for a plan below the current tier it SHALL read `Hạ gói có hiệu lực từ ngày dd/MM/yyyy (hết chu kỳ hiện tại).`, with the day in Vietnam time. Confirming SHALL call the `subscribeAction` Server Action once; its button SHALL be disabled while pending. On success the page SHALL revalidate and compare the plan id of the returned subscription with the requested one. When they are equal it SHALL show the success toast `Đã đăng ký gói <tên gói>`. When the returned subscription is not active, it SHALL show the warning toast `Gói trả phí đã hết hạn. Bạn đang dùng gói Miễn phí.` and no success toast. When the seller asked for a lower plan and the returned active plan is still the current one, it SHALL show `Sẽ chuyển sang gói đã chọn từ dd/MM/yyyy` with the returned period end in Vietnam time. For any other returned active plan it SHALL show the warning toast `Gói đang hoạt động là <tên gói>, không phải gói bạn vừa chọn.` and no success toast. On FAILED_PRECONDITION the page SHALL show the message `Số dư ví không đủ để trả gói này.` with a link `Xem ví` to `/seller/wallet`, and the displayed current plan SHALL not change.

#### Scenario: Upgrade confirm dialog states price and no proration
- **WHEN** a FREE seller activates the PRO `Nâng cấp` button
- **THEN** a dialog shows `199.000đ`, the wallet-debit wording and the immediate-upgrade text, and `Subscribe` has not been called until the seller confirms
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `upgrade dialog states price before any write`

#### Scenario: Confirmed upgrade calls Subscribe once and refreshes
- **WHEN** the seller confirms and then double-clicks the confirm button while the call is pending
- **THEN** `Subscribe` is called exactly once with the PRO plan id, a success toast `Đã đăng ký gói Pro` appears and `/seller/plans` is revalidated
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `confirm calls subscribe once`

#### Scenario: Downgrade dialog names the period end
- **WHEN** a PRO seller with current_period_end 2026-12-12T18:30:00Z activates the FREE or lower-tier `Hạ gói` button
- **THEN** the dialog shows `Hạ gói có hiệu lực từ ngày 13/12/2026 (hết chu kỳ hiện tại).` and no upgrade wording
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `downgrade dialog names the period end`

#### Scenario: Subscribe denied by the gateway shows an error and no change
- **WHEN** `Subscribe` fails with PERMISSION_DENIED or UNAUTHENTICATED
- **THEN** an error toast `Đăng ký gói thất bại.` appears, the current plan card is unchanged and no success toast is shown
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `denied subscribe shows an error and no change`

#### Scenario: Insufficient balance is explained and nothing changes
- **WHEN** `Subscribe` fails with FAILED_PRECONDITION because the balance of 100000 VND is below the PRO price 199000
- **THEN** the seller sees `Số dư ví không đủ để trả gói này.` with a `Xem ví` link to `/seller/wallet`, an error toast appears and after reload the current plan is still FREE
- **VERIFIED BY**: `contexts/growth/promotion/internal/subscription/billing_test.go` `TestSubscribeInsufficientBalanceChangesNothing`, `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee`

#### Scenario: Paying subscription end to end
- **WHEN** a seller with a wallet balance of at least 199000 VND confirms the PRO upgrade
- **THEN** after reload PRO is the current plan with `Hết hạn ngày` 30 days ahead, and the wallet ledger shows one subscription debit of 199000
- **VERIFIED BY**: e2e `seller/seller_plans.feature::Paying subscription end to end`

#### Scenario: A downgrade names the day it starts
- **WHEN** a PRO seller confirms FREE and `Subscribe` returns the PRO plan with a period end of 2026-12-12T18:30:00Z
- **THEN** a success toast `Sẽ chuyển sang gói đã chọn từ 13/12/2026` appears and no text says that the FREE plan is active
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `downgrade that keeps the current plan names the switch date`

#### Scenario: A downgrade of a lapsed plan is not announced as scheduled
- **WHEN** the plans page still shows PRO, the PRO term has expired and the seller confirms FREE, so that `Subscribe` returns the expired PRO subscription
- **THEN** a warning toast `Gói trả phí đã hết hạn. Bạn đang dùng gói Miễn phí.` appears and no text names a day for a switch
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `downgrade of a lapsed plan says the seller is on the free plan`

#### Scenario: Another activated plan is a warning with its name
- **WHEN** a FREE seller confirms PRO and `Subscribe` returns the PREMIUM plan of an earlier paid attempt
- **THEN** a warning toast `Gói đang hoạt động là Premium, không phải gói bạn vừa chọn.` appears and no success toast
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `another activated plan warns with its name`

#### Scenario: An upgrade that keeps the current plan is a warning
- **WHEN** a FREE seller confirms PRO and `Subscribe` returns the FREE plan
- **THEN** a warning toast `Gói đang hoạt động là Miễn phí, không phải gói bạn vừa chọn.` appears and no success toast
- **VERIFIED BY**: apps/seller `src/features/seller/SubscribeButton.test.tsx` `upgrade that returns the current plan warns`

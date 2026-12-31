## MODIFIED Requirements

### Requirement: The plans page shows each plan's price per term and the seller's current plan with its period

`/seller/plans` SHALL read `ListPlans`, `GetMySubscription` and `GetEntitlements` through the gateway in parallel. Each plan card SHALL show `formatPrice(plan.price)` followed by `/ {term_days} ngày` (integer VND, never scaled), the benefits written from the `limits` of that plan, and, on the current plan only, the listing cap from the entitlement `limits`. The current plan SHALL be the tier of the seller's subscription, or FREE when `GetMySubscription` returns none. The current plan card SHALL carry the `Gói hiện tại` Tag and a disabled button; a paid current plan SHALL also show `Hết hạn ngày dd/MM/yyyy` from `current_period_end` and `Tự động gia hạn: Bật` or `Tắt` from `auto_renew`.

#### Scenario: Paid plan prices show as whole VND per term
- **WHEN** a seller opens `/seller/plans` and the catalog has PRO 199000 and PREMIUM 499000 with term_days 30
- **THEN** the PRO card shows `₫199.000/ 30 ngày` and the PREMIUM card shows `₫499.000/ 30 ngày` and no card shows a price above `₫499.000`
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

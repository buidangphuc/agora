## MODIFIED Requirements

### Requirement: Rewards are shown in xu with their status

`/account/referral` SHALL format reward amounts with `formatXu` (integer, vi-VN grouping, suffix " xu") and never with `formatPrice`.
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

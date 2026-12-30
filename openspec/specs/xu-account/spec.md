# xu-account Specification

## Purpose
Gives every user one balance of xu, made of amounts that each expire 12 months after they were earned.

## Requirements

### Requirement: A user has one xu account made of lots that expire

`promotion` SHALL keep every xu amount a user earns as a lot with kind, source, amount, remaining xu and `expires_at`, and SHALL write one history entry in the same transaction. A pair of kind and source SHALL be booked at most once. `expires_at` SHALL be 23:59:59 in Vietnam on the same calendar day 12 months after the day it was earned, and 28 February for 29 February. The balance SHALL be the sum of the remaining xu of the lots whose `expires_at` is in the future; it SHALL NOT be stored. The sum of all entries of a user SHALL equal the sum of the remaining xu of all lots of that user, expired and unswept lots included.

#### Scenario: XU-1 Parallel writers keep the books balanced
- **WHEN** 20 writers book check-ins, rewards and repeated rewards of one user at the same time
- **THEN** every source is booked once and the sum of the entries equals the sum of the remaining xu of all lots
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestParallelXuBookingsKeepTheBooksBalanced`

#### Scenario: XU-2 The expiry date is the same day twelve months later
- **WHEN** xu are earned on 29 February 2028, on 31 December 2026 and at 23:59 in Vietnam on 10 January 2027
- **THEN** they expire at 23:59:59 in Vietnam on 28 February 2029, 31 December 2027 and 10 January 2028
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_test.go` `TestXuExpireAtTheEndOfTheSameDayTwelveMonthsLater`

#### Scenario: XU-3 An expired lot leaves the balance and a younger lot stays
- **WHEN** a check-in lot of 200 xu passed its `expires_at`, no sweep has run and a younger lot of 10000 xu is live
- **THEN** `GetMyXu` answers 10000 xu and the expiry date of the younger lot
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestAnExpiredLotLeavesTheBalanceBeforeTheSweep`

### Requirement: The daily check-in earns xu

`XuService.CheckIn` SHALL book `XU_CHECKIN_AMOUNT` xu, 200 by default, once per user and Vietnam day, and SHALL raise the streak by 1 when the last check-in was the day before and set it to 1 otherwise. `XU_CHECKIN_AMOUNT` SHALL be greater than 0 or the service SHALL NOT start. The caller SHALL be a signed-in user: an anonymous caller SHALL get `UNAUTHENTICATED` and a service principal `PERMISSION_DENIED`.

#### Scenario: XU-4 Two parallel check-ins book one lot
- **WHEN** 20 check-ins of one user on one Vietnam day run at the same time
- **THEN** one of them earns 200 xu, the others earn 0, every answer shows a streak of 1 and one lot exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestParallelCheckInsOfOneDayBookOneLot`

#### Scenario: XU-5 A visitor cannot check in
- **WHEN** a request without a token calls `CheckIn` through the gateway
- **THEN** the gateway answers HTTP 401 and `promotion` receives 0 calls
- **VERIFIED BY**: `edge/gateway/internal/edge/xu_test.go` `TestXuCallsOfAVisitorAreRefused`

#### Scenario: XU-6 An amount of zero is refused at start
- **WHEN** `promotion` starts with `XU_CHECKIN_AMOUNT` 0 or below
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/promotion/internal/config/xu_test.go` `TestXuCheckInAmountMustBePositive`

### Requirement: A released referral reward becomes xu of the inviter

On `referral.events/ReferralRewardReleased` `promotion` SHALL book `amount_xu` for `referrer_id` with `reward_id` as the source and `released_at` as the day it was earned. A record without `reward_id`, `referrer_id` or `released_at`, or with an amount of 0 or less, SHALL go to the DLQ. A reward SHALL be booked once, also when it arrives in a second envelope. A reward of an erased inviter SHALL book nothing and count as handled.

#### Scenario: XU-7 A redelivered reward is booked once
- **WHEN** a released reward of 10000 xu is delivered twice and then in a second envelope with the same `reward_id`
- **THEN** the inviter has one lot of 10000 xu that expires 12 months after `released_at`
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestAReleasedRewardIsBookedOnce`

#### Scenario: XU-8 A malformed reward goes to the DLQ
- **WHEN** a reward has no `reward_id`, no `referrer_id`, no `released_at`, or an amount of 0 or -1
- **THEN** the record is refused as permanent and no lot exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestAMalformedRewardIsRefusedForGood`

### Requirement: Expired xu are swept once

Every hour, and at start, `promotion` SHALL set the remaining xu of each lot whose `expires_at` has passed to 0 and SHALL write one `EXPIRE` entry with the lost amount for it, under the lock of the account. No operation SHALL add xu to a lot whose `expires_at` has passed.

#### Scenario: XU-9 Two sweeps write one entry
- **WHEN** two sweeps run at the same time over an expired lot with 200 remaining xu
- **THEN** the lot has 0 remaining xu, exactly one `EXPIRE` entry of -200 exists and the books stay balanced
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestTwoXuSweepsExpireALotOnce`

### Requirement: A user reads balance and history of the own account

`GetMyXu` SHALL answer balance, streak, last check-in day, and the amount and moment of the next expiry. `ListMyXuEntries` SHALL list the entries newest first in pages of 20 by default and 50 at most. Both SHALL read only the account of the calling user and SHALL answer an empty account with zeros.

#### Scenario: XU-10 Check-in and reward are one balance
- **WHEN** a buyer checks in, receives a released reward of 10000 xu and checks in again on the same day
- **THEN** the balance is 10200 xu before and after the second check-in, and the history has two entries
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestACheckInAndARepeatedRewardAreOneBalance`

#### Scenario: XU-11 The history is paged without gaps
- **WHEN** a user with 5 entries of one moment reads pages of 2
- **THEN** three pages hold every entry once, and another user gets an empty list
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestXuEntriesArePagedWithoutGaps`

### Requirement: The admin sees how many xu are open

`GetXuLiability` SHALL answer the live xu of all users, the live xu that expire in the next 30 days, and the xu earned in the last 30 days by source. It SHALL need `xu.view` of a principal of type user. The page `/admin/xu` of the admin app SHALL show these numbers to `xu.view`, and SHALL say so when they cannot be read.

#### Scenario: XU-12 The report has sums only
- **WHEN** a member with `xu.view` calls `GetXuLiability`, and a principal with `admin` and `promotion.admin` calls it
- **THEN** the first gets the sums of live lots and of the last 30 days, and the second gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_test.go` `TestXuLiabilityNeedsXuView`, `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestXuLiabilitySumsLiveLotsAndRecentEarnings`

### Requirement: The buyer app shows xu and never a false zero

The check-in widget SHALL show balance, streak and, when xu will expire, `X xu hết hạn ngày dd/mm/yyyy`. `/account/xu` SHALL show the same balance and the history in plain Vietnamese. The referral page SHALL link to it. The deletion screen SHALL say how many xu are lost. When the xu cannot be read, each place SHALL say `Chưa tải được số xu` and SHALL NOT show 0.

#### Scenario: XU-13 A failed read is not a zero
- **WHEN** `GetMyXu` fails while the home page, `/account/xu` or the deletion screen is rendered
- **THEN** `Chưa tải được số xu` is shown and no amount of 0 xu
- **VERIFIED BY**: `apps/buyer/src/features/engagement/LoyaltyWidget.test.tsx` `says that the xu could not be read and shows no zero`, `apps/buyer/src/app/(shop)/account/xu/page.test.tsx` `says that the xu could not be read and shows no zero`

#### Scenario: XU-14 The history speaks plain words
- **WHEN** a user with a check-in, a reward and an expiry opens `/account/xu`
- **THEN** the entries read `Điểm danh hằng ngày`, `Thưởng giới thiệu bạn bè` and `Xu hết hạn` with `+200 xu`, `+10.000 xu` and `-200 xu`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/xu/page.test.tsx` `shows the history in plain words`

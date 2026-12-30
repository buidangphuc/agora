# admin-referral-review-ui Specification

## Purpose
The page where staff read the referral rewards that were held back and release or void them.

## Requirements

### Requirement: Admins decide on held referral rewards in the cases screen

`/admin/referrals` SHALL be the page "Thưởng giới thiệu" for callers with `referral.view`, and SHALL offer the decision only with `referral.decide`. It SHALL list held rewards with the inviter, the invited account, the order, the shop, the money paid, the reward in xu and each signal in Vietnamese words, with filters for waiting, approved, paid and voided rewards and a link to the next page. The inviter and the invited account SHALL link to `/admin/users`, where the existing action sets a penalty. A waiting row SHALL offer "Trả thưởng" and "Hủy thưởng"; both SHALL ask for a note in a dialog before the call. A refusal SHALL show a Vietnamese text and never a backend text.

#### Scenario: Admin referral review: The tab lists held rewards with signals in words
- **WHEN** an admin opens the tab with one waiting reward that has two signals
- **THEN** the row shows both signals in Vietnamese, the ids, the amounts, and links to both users
- **VERIFIED BY**: `apps/admin/src/features/admin/ReferralRewardsView.test.tsx` `lists a held reward with its signals in words and links to both users`

#### Scenario: Admin referral review: A decision needs a note
- **WHEN** an admin opens "Hủy thưởng" and confirms without a note, and then with one
- **THEN** nothing is sent the first time and the decision VOID is sent once with the note the second time
- **VERIFIED BY**: `apps/admin/src/features/admin/ReferralRewardsView.test.tsx` `sends a decision only with a note`

#### Scenario: Admin referral review: Decided rewards have no buttons
- **WHEN** an admin opens the filter of voided rewards
- **THEN** the rows show the decision and the note and offer no decision button
- **VERIFIED BY**: `apps/admin/src/features/admin/ReferralRewardsView.test.tsx` `shows the decision of a voided reward and no button`

#### Scenario: Admin referral review: Refusals read in Vietnamese
- **WHEN** the resolve is refused as already decided, or audit is unavailable
- **THEN** the admin reads a Vietnamese text for each and no backend text
- **VERIFIED BY**: `apps/admin/src/features/admin/referralRewardActions.test.ts` `turns each refusal into a Vietnamese text`

#### Scenario: Admin referral review: The page needs the admin scope and survives a failed read
- **WHEN** a signed-in user without `referral.view` opens the page, and an admin opens it while the read fails
- **THEN** the first gets the 403 screen without a call, and the second the tabs with an error text
- **VERIFIED BY**: `apps/admin/src/app/admin/referrals/referral.test.tsx` `refuses a user without referral.view`, `apps/admin/src/app/admin/referrals/referral.test.tsx` `keeps the heading when the read fails`

## Why

A buyer has two numbers of xu that never meet. The daily check-in gives 10 coins in `engagement`; a released referral reward is only
a sum in `referral`, and its event `ReferralRewardReleased` has no consumer. Neither expires, and when a read fails the home page
shows 0.

## What Changes

- `promotion` owns one xu account per user (ADR-0024). Every amount is a lot with its own expiry date, 12 months after it was
  earned. The balance is the sum of the live lots and is never stored. An append-only entry list is the history.
- The daily check-in moves from `engagement` to `promotion` and gives `XU_CHECKIN_AMOUNT` xu, 200 by default.
  **BREAKING**: `EngagementService.CheckIn` and `GetLoyalty`, the tables `checkins` and `loyalty_accounts` and their gateway
  routes are removed. Balances start at 0 again.
- `promotion` books `ReferralRewardReleased` for the inviter.
- An hourly sweep closes expired lots and writes one `EXPIRE` entry per lot.
- New `XuService`: `CheckIn`, `GetMyXu`, `ListMyXuEntries` for the signed-in user, `GetXuLiability` for `promotion.admin`.
- Buyer app: the check-in widget shows balance, streak and the next expiry; new page `/account/xu`; the referral page links to it;
  the deletion screen says how many xu are lost. A failed read says so and never shows 0.
- Admin app: a card on the voucher page with open xu, xu that expire in 30 days and xu earned in 30 days by source.
- The erasure of a user deletes the account, lots and entries. Late events and calls book nothing.

## Capabilities

### New Capabilities
- `xu-account`: one xu balance per user, with lots that expire.

### Modified Capabilities
- `engagement-user-erasure`: check-ins and loyalty leave the erasure.
- `engagement-sdk-runtime`: the gate table loses two RPCs.
- `vietnam-business-day`: the check-in is a call of `promotion`.
- `promotion-user-erasure`: the erasure deletes the xu account.
- `edge-route-policy`: the xu calls need a signed-in user, the xu report needs `promotion.admin`.

## Impact

`contracts/platform/{promotion,engagement}/v1`, `contracts/buf.yaml`, `contexts/growth/promotion` (migration `0004`),
`contexts/community/engagement` (migration `0003`), `edge/gateway`, `apps/buyer`, `apps/admin`, `e2e`, `docs`. One new setting in
`promotion`. No new call between services: `promotion` already reads `referral.events`.

## Non-goals

- Xu cannot be spent yet. No text promises it.
- Coins of the old check-in are not moved.
- `ReferralRewardReleased` keeps its fields; `referral` does not change.

## Non-functional requirements

- Parallel bookings of one user never lose or double an amount: the sum of the entries equals the sum of the remaining xu of all lots.
- A read sums at most about 366 live lots per user and year.
- The sweep works in batches of 100 accounts, each in its own transaction.

## Data classification

personal data: user id, check-in days, xu amounts and dates, and the reward id of a referral. All are deleted when the user is
erased. Logs carry fingerprints only. The admin report has sums only.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Xu balance | Tampering: a user books xu twice with parallel or repeated calls | Unique lot per user and day and per reward id, account row lock |
| Xu balance | Spoofing: a caller names another user | The user is the principal and never a request field |
| History | Information disclosure: a user reads another one's entries | Reads are keyed on the principal |
| Erased user | A late event or a live token creates the account again | The keyed hash of erased users is checked in the booking transaction |
| Xu report | Elevation of privilege | `promotion.admin` at the edge and `admin` with `promotion.admin` in the service |
| Reward event | Tampering: a record without a user or with an amount of 0 | Dead-lettered, nothing is booked |

## Rollout and rollback

Contract, `promotion` and the gateway go out before the apps; `engagement` drops its tables last. Nothing is in production, so the
rollback is the previous version with empty check-in tables.

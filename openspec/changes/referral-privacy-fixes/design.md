# Privacy review of referral (P1-41)

Read on 2026-12-25 on `next/backlog-2` at 35a277d0d, against the code of today and not only the changes of 2026-11-06. A technical review: it does not replace the DPO.

STATUS: needs-human (legal basis and retention, see the questions). One blocking finding, fixed here.

## Where user ids are

| Field | Purpose | After `UserErased` | Limit while the account lives | Result |
|---|---|---|---|---|
| `referral_codes.user_id` | own invite code | deleted | none | ok |
| `referral_accounts.user_id` | age of the account | deleted | none, stored for every account | DL-12 |
| `referral_buyer_orders.buyer_id` | first order | deleted | none, stored for every account | DL-12 |
| `referrals.referrer_id`, `referee_id`, `code` | who invited whom | kept | none | DL-12, PL-4 |
| `referral_rewards.user_id`, `referee_id`, `order_id` | reward ledger | kept, open rewards end | none | DL-12, PL-4 |
| `referral_rewards.seller_id`, `resolved_by` | review of a reward | cleared | none | ok |
| `referral_rewards.note` | free text of the admin | kept | none | DL-5, PL-4 |
| `share_links.created_by`, `dedupe_key` | owner of the link | cleared | none | ok |
| `share_links.target_id`, `og_title`, `og_image_url` of a shop | target | **kept** | 180 days unused without an owner, else none | R1, fixed |
| `share_links.target_id` of an invite | invite code of the owner | kept | none | R2, DL-12 |
| `referral_erased_users.user_hmac` | refuse late events | kept, keyed hash | none | DL-5 |
| `referral_outbox_events.payload` | events to send | published rows go after 7 days | failed rows: none | DL-11 |
| `ReferralAttributed`, `ReferralRejected`, `ReferralRewardReleased` | reward, voucher | in the topic | retention of the topic | DL-11 |
| audit event of a decision | who decided | kept in `audit` | none | DL-19 |

Logs hold `logx.PrincipalFP` or no user. `GetMyReferral` and `ListReferralRewards` give an inviter no id of an invitee. The admin calls need the admin scope, and a decision is audited.

## Findings

| Id | Level | Finding | Outcome |
|---|---|---|---|
| R0 | was BLOCKING | A late `UserRegistered` or `OrderCompleted` brings an erased user back (candidate of the design of F6) | Not present: `erased-users-late-events` added a keyed mark, checked under the lock of the erasure. Its tests are `TestLateEventsOfAnErasedUserStoreNothing`, `TestALateEventDuringTheErasureStoresNothing` |
| R1 | BLOCKING | `store/postgres.go` `EraseUser` leaves the id of a seller in the shop links of other people | Fixed by this change |
| R2 | QUESTION | The invite link of an erased user stays with the code, and `referrals.code` leads from the code to the user id | Question added to DL-12 |
| R3 | QUESTION | Basis and period of the invitation records, the ledger, the facts stored for every account, the admin's note and the keyed hash | Already asked: DL-12, PL-4, DL-5 |
| R4 | MINOR | A person who knows the id of an erased seller can make a new link with it | Accepted: the caller supplies the id, `referral` learns nothing new, and a link without an owner ends after 180 days unused |

The form of the mark: F6 asked for the form of F5 (SHA-256, 14 days). `referral` already has a stricter one (HMAC-SHA256 under a secret) without a limit. It stays, because its period is question 3 of DL-5.

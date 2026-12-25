# Privacy review of promotion (P1-41)

Read on 2026-12-25 on `next/backlog-2` at 5de4e0337, with the saved vouchers (K12), against the code of today. A technical review: it does not replace the DPO. The half of `referral` is in the change `referral-privacy-fixes`.

STATUS: needs-human (legal basis and retention, see the questions). One finding fixed here, one decision for the owner (P2).

## Where user ids are

| Field | Purpose | After `UserErased` | Limit while the account lives | Result |
|---|---|---|---|---|
| `new_user_voucher_state.user_id` | one new-user voucher per account | deleted | 30 days after the issue; none for a row that never got a voucher | ok |
| `vouchers.owner_user_id` | personal voucher | kept, voucher ended | none | DL-5, DL-12 |
| `vouchers.seller_id` | shop voucher | kept, voucher **stays active** | none | P2, DL-5 |
| `voucher_reservations.buyer_id`, `order_id` | use of a voucher | kept | released and expired: 30 days; used: none | DL-5, PL-4 |
| `voucher_saves.user_id` | saved vouchers | deleted | none; dead saves go at the next save | P3, DL-10 |
| `flash_sale_campaigns.seller_id` | owner of the sale | kept, campaign not ended | none | P2, DL-5 |
| `campaign_idempotency.actor_id` | repeat of a create call | kept | 24 hours, then a daily purge | P5 |
| `seller_subscriptions.seller_id` | plan | kept, plan ended | none | DL-5 |
| `ad_campaigns.seller_id` | owner of the ad | kept, campaign ended | none | DL-5 |
| `ad_click_days.clicker_key` | one bid per buyer and day | kept, SHA-256 of campaign and user without a key | at most 3 days | P4, DL-5 |
| `xu_accounts`, `xu_lots`, `xu_entries` | xu | deleted | none | PL-7 |
| `xu_holds.user_id` | xu in an order | emptied; `order_id` stays | none | PL-4, PL-7 |
| `promotion_erased_users.user_hmac` | refuse late events and calls | kept, keyed hash | none | DL-5 |
| `flash_sale_holds`, `ad_impressions`, `promotion_processed_events` | stock, ads, repeats | no user id | 30 days | ok |
| Audit events: `actor_id`, metadata `seller_id` | who changed a voucher, sale or ad | kept in `audit` | none | DL-19 |

`promotion` publishes no event. It reads `UserRegistered`, `UserErased` and the events of `referral`; a record that fails goes to the DLQ as it is (DL-11).

A caller reads only their own vouchers, saves, xu and plan: the user is the principal and never a request field. A personal voucher of someone else is `NOT_FOUND`. Every insert of a user id looks for the mark under the lock of the erasure (`store.LockLiveUsers`), except the verdict sweep, whose row lock orders it with the erasure (PRO-12). `UpsertSubscription` has no such look-up and no caller in the service.

## Findings

| Id | Level | Finding | Outcome |
|---|---|---|---|
| P0 | was BLOCKING | A late sign-up or verdict brings an erased user back or issues a voucher (candidate of the design of F6) | Not present: `erased-users-late-events` added the mark. Its tests are `TestLateEventsOfAnErasedUserCreateNothing`, `TestALateEventDuringTheErasureCreatesNothing` |
| P1 | BLOCKING | The error of a failed look-up holds the raw seller id (`GetActiveSubscriptionBySeller`) or the voucher code (`GetByCode`). `grpcx.Status` logs that text, also when the caller only cancels the request | Fixed by this change |
| P2 | DECISION | The shop vouchers and flash sales of an erased seller stay active. `GetVoucher`, `ListVouchers` and, since K12, `ListMyVouchers` of a buyer who saved one return the raw seller id, for a shop that is gone. PRO-2 of `promotion-user-erasure` asks for exactly this | Not changed, because it would reverse an accepted requirement and change what buyers see. Recommendation: end them in the erasure, as ad campaigns are ended. The id that stays in the row is a question of DL-5 |
| P3 | QUESTION | A saved voucher shows an interest and has no limit while the account lives | Added to DL-10 and table 4.2 |
| P4 | QUESTION | The key of an ad click has no secret: who knows a user id can test it. It outlives the erasure by at most 3 days | Added to DL-5 and table 4.2 |
| P5 | MINOR | `campaign_idempotency` keeps the id of an erased admin or seller for up to 2 days | Accepted: short, needed against a repeated call, never returned |
| P6 | QUESTION | Basis and period of the ids that stay in vouchers, uses, plans and ads | Already asked: DL-5, DL-12, PL-4 |

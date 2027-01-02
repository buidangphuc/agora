# Check table for `cau-hoi-dpo-phap-che.md`

Internal. Do not send this file. It proves each statement about today's behaviour in the Vietnamese document.

- Code read: branch `next/backlog` at `93321a05c`, 2026-12-25. K7, K8a, K19 and T3 are merged there, and their claims were read again. A line number is the line at that commit, so read a cited file there (`git show 93321a05c:<path>`). Since then the SQL files moved from `internal/store/migrations` of a service to `contexts/<context>/migrations/<unit>`. Only the row about backups in DL-5 was read again after that, in the tree that holds the move.
- "Test" names the test that proves the claim. It was found by reading, not run for this document. "none" means that no test was found; the case is in section 4.
- "Reread" names the packages in progress that will change the claim. Read those rows again after the packages are merged, and all rows on the day of sending.
- The proposals in the document are product proposals written with it. The owner has not approved them.

This document is the only list of questions for the DPO and legal. A later package adds its question to the Vietnamese document and its claims here, not to `BACKLOG.md`.

## 1. Questions and backlog ids

| Question | Backlog id | Result of the check | Reread |
|---|---|---|---|
| PL-1 | P2-TL-LAW.1 | True. Added: erasure is put off without limit while an obligation is open, and the user is not told. | M4, M8 |
| PL-2 | P1-07, P2-TL-LEGALTEXT, S-67 | True. Added: the KYC consent is a checkbox only, nothing is stored. | M8, K8f |
| PL-3 | P1-15 | True, 7 entries. A hit sends the listing to an admin, it does not block it. | |
| PL-4 | P2-TL-LAW.5 | True. | M4, M8, K8b to K8f, K16 |
| PL-5 | new, from the design of C8 | Today and planned behaviour are kept apart in the text. | K8b to K8f |
| PL-6 | new, from the design of C8 | Same. | K8b, K8d |
| PL-7 | new, from the design of C8 | Same. | K8b, K8d |
| PL-8 | new, from the design of C8 | Same. | K8c, K8d, K8f |
| DL-1 | P2-TL-LAW.2 | The row was incomplete: the stored events also carry the account id, the visitor id, the session id and the search text, and some reports follow single accounts. | |
| DL-2 | P2-TL-LAW.3 | True. Added: buyer votes on the assistant are deleted, the cookies of Google are not. | |
| DL-3 | P1-09.4 | The row was wrong and incomplete: `session` lives 1 hour, not 30 days; `agora_auth_evt` is also set at login; 12 cookies and 4 storage keys exist, not 4 cookies. | |
| DL-4 | P1-09.10 | True. | K16 |
| DL-5 | P2-TL-LAW.4 | True. Added: the admin's text of a dispute, the reason of a refund and an empty account row stay. | M4, M8, K8b to K8f, K16 |
| DL-6 | P2-TL-IMAGES | True. Added: the address of an image stays public. | |
| DL-7 | X-46 | True. | |
| DL-8 | P2-TL-LAW.8 | Half wrong: training files keep the original id, model artifacts do not hold any user id. | |
| DL-9 | P1-09.9 | True. Only the rating is used, not the text. | |
| DL-10 | P1-09.1 | Corrected: a report is not deleted after 2 years, the reporter and the note are blanked. Only released or expired holds go after 30 days. | K8b |
| DL-11 | P1-09.2 | True. Added: outbox rows that could not be sent have no limit. | |
| DL-12 | P1-09.5 | True. Added: the sign-up date and the first order date of every account, and what an admin sees of a held reward. | |
| DL-13 | new, from the design of C8 | No such comparison exists; the four signals of K7 use data that was there before. | |
| DL-14 | P1-09.11 | Outdated: the address is collected and used since T1 and T2, with a mock sender. K19 added the phone number as a login, without a check that it belongs to the person. | |
| DL-15 | P2-TL-LAW.7 | True. Added: what the export leaves out. | K16 |
| DL-16 | P2-TL-LAW.6 | True. Added: the record of a rejected submission stays, an unreviewed one has no limit. | |
| DL-17 | P1-09.3 | Incomplete: with consent the browser also sends events and a keyed hash of the account id. | |
| DL-18 | P1-09.8 | True. Added: chat messages go to the reply suggestions; Langfuse has no retention and is not part of the erasure. | |
| DL-19 | P1-10 | True. | M8 |
| DL-20 | P1-09.6 | True. Added: a suspended or banned user cannot log in, so cannot export or delete. | M8 |
| DL-21 | P1-09.7 | True. Added: masked questions and chat messages in the logs of the AI service, and the counter of failed logins. | |
| DL-22 | P1-09.12 | True. | |
| DL-23 | P1-09.13 | True. | K16 |

## 2. Claims

| Question | Claim | Code | Test |
|---|---|---|---|
| PL-1 | The cancel window is 48 hours, the sweep runs each hour | `contexts/identity/identity/internal/config/config.go:130`, `contexts/identity/identity/internal/config/config.go:131` | `TestEraserErasureCompletesWithin49HoursOfRequestWithHourlySweeps` `contexts/identity/identity/internal/identity/erasure_sweeper_test.go:176` |
| PL-1 | The password is needed | `contexts/identity/identity/internal/identity/account_deletion.go:88` | `TestRequestAccountDeletionWrongPasswordSchedulesNothing` `contexts/identity/identity/internal/rpc/privacy_deletion_test.go:219` |
| PL-1 | Open orders, open returns, a wallet that is not 0 and pending payouts refuse the request | `contexts/identity/identity/internal/identity/account_deletion.go:109` | `TestRequestAccountDeletionNamesEveryBlocker` `contexts/identity/identity/internal/rpc/refusal_reasons_test.go:61` |
| PL-1 | An obligation that appears later puts the erasure off, without a limit; only a log line says so | `contexts/identity/identity/internal/identity/erasure_sweeper.go:104`, `contexts/identity/identity/internal/identity/erasure_sweeper.go:138` | `TestEraserOpenObligationDefersErasure` `contexts/identity/identity/internal/identity/erasure_sweeper_test.go:311` |
| PL-1 | A negative balance does not refuse: only the withdrawable and the held amount are reported (M4 changes this) | `contexts/payment/payment/internal/store/obligations.go:30` | none |
| PL-2 | Seven pages hold a placeholder, the footer has four empty fields | `apps/buyer/content/legal/chinh-sach-bao-mat.md:6`, `apps/buyer/src/features/legal/operator.ts:1` | `apps/buyer/src/features/legal/content.test.ts:31`, `apps/buyer/src/features/legal/operator.test.ts:6` |
| PL-2 | Sign-up stores two consent records with their version | `contexts/identity/identity/internal/store/users_pg.go:103` | `TestRegisterWithCurrentVersionsStoresTwoConsentRecords` `contexts/identity/identity/internal/rpc/register_consent_test.go:91`; e2e `e2e/tests/e2e/features/frontend/legal_signup.feature:6` |
| PL-2 | A new version asks again | `apps/buyer/src/features/legal/LegalReacceptance.tsx:39` | `apps/buyer/src/features/legal/LegalReacceptance.test.tsx:61` |
| PL-2 | The KYC checkbox is required on the screen; no consent purpose for KYC exists, so nothing is stored | `apps/seller/src/features/seller/verification/KycUploadForm.tsx:37`, `contracts/platform/identity/v1/identity.proto:697` | screen only: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx:47` |
| PL-2 | Order times: 24 hours to pay, completed after 7 days, 15 days to return, 3 days to accept, 3 days to refund | `contexts/ordering/order/internal/config/config.go:69`, `contexts/ordering/order/internal/config/config.go:73`, `contexts/ordering/order/internal/config/config.go:74`, `contexts/ordering/order/internal/config/config.go:75`, `contexts/ordering/order/internal/config/config.go:76` | defaults read only |
| PL-2 | The return window starts when the order is completed; the automatic refund is only for an order paid online | `contexts/ordering/order/internal/store/order_status.go:101`, `contexts/ordering/order/internal/store/return.go:356` | `TestAutoRefundNeverTouchesACashReturn` `contexts/ordering/order/internal/order/auto_refund_test.go:79` |
| PL-2 | Cash on delivery: the seller marks the return as settled outside; a rejected return and cash not received can be escalated | `contexts/ordering/order/internal/order/transitions.go:102`, `contexts/ordering/order/internal/store/dispute_hold.go:41` | `TestCanEscalateTable` `contexts/ordering/order/internal/order/can_escalate_test.go:18` |
| PL-3 | The list has 7 entries and a hit sends the listing to `pending_review` | `contexts/catalog/listing/internal/screen/terms.txt:2`, `contexts/catalog/listing/internal/listing/listing.go:495` | `TestDefaultTermsEmbedded` `contexts/catalog/listing/internal/screen/screen_test.go:22` |
| PL-4 | Orders: address, name, phone and return reason are masked, the rest stays with the original id | `contexts/ordering/order/internal/store/user_erasure.go:38` | `TestEraseUser` `contexts/ordering/order/internal/store/user_erasure_test.go:128` |
| PL-4 | Payouts: account number and name are emptied, bank code and amount stay | `contexts/payment/payment/internal/store/obligations.go:32` | `TestEraseSellerPayouts` `contexts/payment/payment/internal/store/payout_erasure_test.go:47` |
| PL-4 | Payments and ledger are not touched by the erasure and have no purge; of a refund only the staff note of an erased buyer is emptied (`erase-staff-notes`) | `contexts/payment/payment/internal/store/obligations.go` | ledger: `TestEraseSellerPayouts` `contexts/payment/payment/internal/store/payout_erasure_test.go`; refund note: `TestErasingABuyerEmptiesTheNotesOfTheirRefunds` `contexts/payment/payment/internal/store/refund_note_erasure_test.go` |
| PL-4 | Consent records stay | `contexts/identity/identity/internal/store/account_deletion.go:144` | `TestEraseDueKeepsConsentAndSellerTermsProof` `contexts/identity/identity/internal/store/account_deletion_pg_test.go:179` |
| PL-4 | (M8, `a76fd74c9`) A payout keeps its transfer code and the code of a rejection or failure | `contexts/payment/migrations/payment/0012_seller_money.up.sql:6` | `contexts/payment/payment/internal/store/payout_columns_pg_test.go` |
| PL-4 | (M8, `a76fd74c9`) A correction and a debt keep amount, reason, time, account and order ids, and have no column for a bank reference or a note | `contexts/payment/migrations/payment/0012_seller_money.up.sql:37` | `contexts/payment/payment/internal/store/schema_pg_test.go` |
| PL-4 | (M8, `a76fd74c9`) `payment` keeps the id and the time of an erased account and sends it no event | `contexts/payment/migrations/payment/0012_seller_money.up.sql:1`, `contexts/payment/payment/internal/store/seller_money.go:75` | `TestAnErasedReaderGetsNoEvent` `contexts/payment/payment/internal/store/seller_money_pg_test.go:16` |
| PL-4 | (M8) Money that the bank returns for an erased account stays with Agora and is not paid out (question 4) | `contexts/payment/payment/internal/store/payout_tx.go:255` | `TestThePayoutOfAnErasedOwnerIsUnclaimed` `contexts/payment/payment/internal/store/payout_states_pg_test.go:88` |
| PL-5 | 200 xu per daily check-in, booked in one account; no call spends xu | `contexts/growth/promotion/internal/config/config.go:86`, `contexts/growth/promotion/internal/store/migrations/0004_xu_accounts.up.sql:8` | `TestParallelCheckInsOfOneDayBookOneLot` `contexts/growth/promotion/internal/store/xu_pg_test.go:164` |
| PL-5 | An invite earns 10,000 xu, booked into the same account when the reward is released | `contexts/growth/referral/internal/config/config.go:14`, `contexts/growth/promotion/internal/consumer/xu_reward.go:45` | read only |
| PL-5 | The planned rules | `plans/after-track-d/backlog.md:9`, `plans/after-track-d/backlog.md:10` | plan, not code |
| PL-6 | A lot ends at the end of the day 12 months after it was earned; the page shows the next date; no notice is sent | `contexts/growth/promotion/internal/store/xu.go:70`, `apps/buyer/src/app/(shop)/account/xu/page.tsx:87` | `TestXuExpireAtTheEndOfTheSameDayTwelveMonthsLater` `contexts/growth/promotion/internal/store/xu_test.go:12` |
| PL-6 | The account, lots and entries are deleted with the user, and the privacy page says how many xu are lost | `contexts/growth/promotion/internal/store/erasure.go:36`, `apps/buyer/src/features/privacy/XuLossNote.tsx:9` | `TestAnErasureAndCheckInsOfOneUserEndWithoutAnAccount` `contexts/growth/promotion/internal/store/xu_pg_test.go:304` |
| PL-6 | The planned 30 days for xu that expired meanwhile | `plans/after-track-d/backlog.md:12` | plan, not code |
| PL-7 | One entry for each earning and each expiry, no purge | `contexts/growth/promotion/internal/store/migrations/0004_xu_accounts.up.sql:27` | `TestTwoXuSweepsExpireALotOnce` `contexts/growth/promotion/internal/store/xu_pg_test.go:226` |
| PL-8 | For an order paid online the seller is credited the discount paid by the platform | `contexts/payment/payment/internal/store/commission.go:44` | `TestConsumer_PlatformVoucherIsCreditedToTheSellerOnTopOfThePaidAmount` `contexts/payment/payment/internal/settlement/breakdown_test.go:102` |
| DL-1 | The banner starts with every group unchecked and has "Từ chối tất cả" | `apps/buyer/src/features/consent/ConsentBanner.tsx:33` | `apps/buyer/src/features/consent/ConsentBanner.test.tsx:64` |
| DL-1 | The browser sends events and creates both ids without looking at the consent | `packages/web/analytics/src/dispatcher.ts:61` | `packages/web/analytics/src/dispatcher.test.ts:54` |
| DL-1 | The gateway keeps the event, masks the text, and removes only the Google client id | `edge/gateway/internal/edge/collector.go:286`, `edge/gateway/internal/edge/collector.go:342` | `TestConsentStamp_ClientIdIsBlankWithoutAnalyticsConsent` `edge/gateway/internal/edge/consent_cookie_test.go:181`; e2e `e2e/tests/e2e/features/tracking/consent.feature:19` |
| DL-1 | The account id comes from the session cookie of a signed-in visitor | `edge/gateway/internal/edge/collector.go:409` | `TestHandleTrackLoopEventPrincipalFromCookie` `edge/gateway/internal/edge/collector_test.go:343`; together with a refusal: none |
| DL-1 | The warehouse stores visitor id, session id, account id and search text whatever the consent says | `contexts/analytics/analytics/internal/events/tracking.go:47` | `TestLegacyPayloadWithoutConsentIsStoredAsNoConsent` `contexts/analytics/analytics/internal/events/tracking_test.go:163` |
| DL-1 | Reports have no consent filter; the retention report follows accounts; earlier anonymous events are joined to the account | `contexts/analytics/analytics/internal/query/reports.go:25`, `contexts/analytics/analytics/internal/warehouse/duckdb/schema.go:223` | with refused events: none |
| DL-1 | Personal recommendations use consented events only; the popularity of a listing counts all | `contexts/ai/featurestore/registry/sql/als_interactions_v3.sql:12`, `contexts/ai/featurestore/registry/sql/item_popularity_v2.sql:4` | `contexts/ai/featurestore/tests/test_consent_filter.py:105` |
| DL-2 | Old events stay until 13 months or the erasure; training leaves out events before the last refusal | `contexts/analytics/analytics/internal/warehouse/duckdb/retention.go:13`, `contexts/ai/featurestore/registry/sql/als_interactions_v3.sql:13` | `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py:274`; that old events stay: none |
| DL-2 | A withdrawal of analytics deletes the votes on the assistant in a daily sweep | `contexts/ai/eval/internal/config/config.go:36` | `TestWithdrawnConsentDeletesFeedbackAndBehaviour_ER27` `contexts/ai/eval/internal/consent/sweep_test.go:218` |
| DL-2 | Nothing deletes the cookie of Google: `_ga` is only read | `packages/web/analytics/src/map.ts:74` | none |
| DL-3 | Lifetimes of the login cookies | `packages/web/session/src/config.ts:23`, `packages/web/session/src/config.ts:24`, `packages/web/session/src/config.ts:45`, `packages/web/session/src/config.ts:46` | `packages/web/session/src/cross-app.test.ts:49` |
| DL-3 | The password flag of the admin app, name and 8 hours | `apps/admin/src/lib/gateway/session-cookie.ts:34`, `apps/admin/src/features/auth/actions.ts:47` | `apps/admin/src/features/auth/actions.test.ts:350` |
| DL-3 | `agora_auth_evt`: 60 seconds, set at login and at sign-up, also by the seller app | `packages/web/session/src/auth-event.ts:6`, `apps/buyer/src/features/auth/actions.ts:200`, `apps/seller/src/features/auth/actions.ts:105` | `apps/seller/src/features/auth/actions.test.ts:583` |
| DL-3 | `agora_ref`: 7 days, set by an invite link, deleted at sign-up | `apps/buyer/src/app/(shop)/s/[code]/route.ts:10`, `apps/buyer/src/features/auth/actions.ts:203` | `apps/buyer/src/app/(shop)/s/[code]/route.test.ts:49` |
| DL-3 | `agora_consent`: 180 days; the two dismissal cookies: 14 days | `packages/web/analytics/src/consent.ts:2`, `apps/buyer/src/features/welcome/actions.ts:15` | `packages/web/analytics/src/consent.test.ts:58`, `apps/buyer/src/features/welcome/actions.test.ts:15` |
| DL-3 | Browser storage: visitor id and session id, terms check, side bar | `packages/web/analytics/src/dispatcher.ts:6`, `packages/web/analytics/src/dispatcher.ts:7`, `apps/buyer/src/features/legal/LegalReacceptance.tsx:11`, `apps/seller/src/features/seller/SellerSidebar.tsx:10` | names read only |
| DL-3 | The list is complete: grep over cookie writes and storage use in `apps`, `packages/web`, `edge` and `contexts`, without tests. The template in `packages/web/template` also sets a `refreshed` cookie, but no app ships it | `packages/web/template/lib/session.ts:8` | grep |
| DL-3 | The seller and the admin app have no banner; the banner is mounted by the buyer app only | `apps/buyer/src/features/consent/ConsentBanner.tsx:39` | grep |
| DL-4 | The page reads the default address, asks for the fee of its city and shows both; nothing is written | `apps/buyer/src/features/listing/ShippingInfo.tsx:50` | `apps/buyer/src/features/listing/ShippingInfo.test.tsx:39` |
| DL-5 | Identity deletes addresses, sessions, login history, codes and mails, and blanks phone, display name, password and email; the row stays | `contexts/identity/identity/internal/store/account_deletion.go:144`, `contexts/identity/identity/internal/store/account_deletion.go:150` | `TestEraseDueErasesDueAccount` `contexts/identity/identity/internal/store/account_deletion_pg_test.go:111` |
| DL-5 | Cart deleted | `contexts/ordering/order/internal/store/user_erasure.go:53` | `TestEraseUser` `contexts/ordering/order/internal/store/user_erasure_test.go:128` |
| DL-5 | Notifications, alerts and settings deleted | `contexts/messaging/notification/internal/store/erase_pg.go:18` | `TestEraseDeletesAllRowsOfTheUser` `contexts/messaging/notification/internal/store/erase_pg_test.go:106` |
| DL-5 | Favourites, collections, follows, history and own reports deleted (xu: see PL-6) | `contexts/community/engagement/internal/store/erase_pg.go:37` | `TestEraseDeletesFavouritesFollowsReportsAndVotes` `contexts/community/engagement/internal/store/erase_pg_test.go:295` |
| DL-5 | Saved searches deleted | `contexts/catalog/search/internal/events/erasure.go:41` | `TestRunIndexerErasesTheSavedSearchesOfAnErasedUserAfterAnUndecodableRecord` `contexts/catalog/search/internal/app/erasure_run_test.go:47` |
| DL-5 | KYC files and records deleted | `contexts/identity/verification/internal/events/user_erased.go:69` | `TestScenarioUserErasedRemovesTheUsersKYCData` `contexts/identity/verification/internal/events/user_erased_test.go:121` |
| DL-5 | Listings, bundles, featured products and the shop copy deleted | `contexts/catalog/listing/internal/store/seller_erasure.go:52` | `TestEraseSellerListingsDeletesEveryStatus` `contexts/catalog/listing/internal/store/seller_erasure_test.go:82`; e2e `e2e/tests/e2e/features/domain/seller_erasure.feature:10` |
| DL-5 | Warehouse: events and orders get a random name, favourites and follows are deleted | `contexts/analytics/analytics/internal/warehouse/duckdb/erase.go:33`, `contexts/analytics/analytics/internal/warehouse/duckdb/erase.go:124` | `TestErasureRekeysTrackingAndStitchedAnonymousRows` `contexts/analytics/analytics/internal/warehouse/duckdb/erase_test.go:148` |
| DL-5 | Reviews, questions and answers get `erased`; text, rating and image links stay | `contexts/community/engagement/internal/store/erase_pg.go:31`, `contexts/community/engagement/internal/store/erase_pg.go:32` | `TestEraseReviewKeepsRatingAndTextUnderAnonymisedAuthor` `contexts/community/engagement/internal/store/erase_pg_test.go:136`; image links: none |
| DL-5 | Disputes: reason and evidence of the claimant go, the staff `resolution` is emptied for claimant and defendant, the note of a listing report for the seller (`erase-staff-notes`) | `contexts/community/engagement/internal/store/erase_pg.go` | `TestEraseAnonymisesClaimantDisputeAndBlanksFreeText` `contexts/community/engagement/internal/store/erase_pg_test.go`; `TestErasingAnAccountEmptiesTheStaffNotesAboutIt` `contexts/community/engagement/internal/store/erase_notes_pg_test.go` |
| DL-5 | Chat: text and name are replaced, the ids stay | `contexts/messaging/chat/internal/store/erase_pg.go:24` | `TestEraseReplacesUserMessagesAndKeepsThread` `contexts/messaging/chat/internal/store/erase_pg_test.go:124` |
| DL-5 | Vouchers, plans and campaigns are ended and keep the id | `contexts/growth/promotion/internal/store/erasure.go:45`, `contexts/growth/promotion/internal/store/erasure.go:53`, `contexts/growth/promotion/internal/store/erasure.go:59` | `TestEraseUser` `contexts/growth/promotion/internal/store/erasure_test.go:108` |
| DL-5 | Saved vouchers are deleted | `contexts/growth/promotion/internal/store/erasure.go:42` | `TestTheErasureDeletesTheSaves` `contexts/growth/promotion/internal/store/voucher_save_pg_test.go:110` |
| DL-5 | The shop vouchers and flash sales of an erased seller are ended; the rows keep the seller id, and a look-up by code returns it | `contexts/growth/promotion/internal/store/erasure.go:45`, `contexts/growth/promotion/internal/store/erasure.go:49`, `contexts/growth/promotion/internal/rpc/common.go:154` | `TestEraseUserEndsTheShopVouchersAndFlashSales` `contexts/growth/promotion/internal/store/erasure_shop_test.go:11`; the look-up read only |
| DL-5 | A click on an ad keeps a SHA-256 of campaign and user without a key, at most 3 days | `contexts/growth/promotion/internal/store/sponsored.go:291`, `contexts/growth/promotion/internal/consumer/sweeper.go:59` | read only |
| DL-5 | Referral: code and account rows go, `referrals` and `referral_rewards` stay; the note of the admin is emptied for referrer, referee and seller (`erase-staff-notes`); the shop and the admin of a reward are cleared when they are erased | `contexts/growth/referral/internal/store/postgres.go` | `TestEraseUserVoidsPendingRewardsAndKeepsLedger` `contexts/growth/referral/internal/store/erasure_test.go`; `TestEraseUserEmptiesTheReviewNotesAboutThem` `contexts/growth/referral/internal/store/erasure_note_pg_test.go` |
| DL-5 | Recommendations and the assistant's temporary chat are deleted | `contexts/ai/recsys/recsys/erasure/consumer.py:143`, `contexts/ai/ai/app/modules/messaging/erasure/consumer.py:110` | `contexts/ai/recsys/tests/test_erasure.py:244`, `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py:220` |
| DL-5 | Six stores keep a keyed hash without a limit: promotion, referral, warehouse, GA4 relay, recommendations, assistant quality | `contexts/growth/promotion/internal/store/erased.go:29`, `contexts/growth/referral/internal/store/erased.go:25`, `contexts/analytics/analytics/internal/warehouse/duckdb/erase.go:30`, `contexts/analytics/analytics/internal/ga4relay/store_sql.go:80`, `contexts/ai/recsys/recsys/erased.py:25`, `contexts/ai/eval/internal/erasure/steps.go:102` | `TestAnErasedUserIsRememberedByKeyedHashWithoutExpiry` `contexts/growth/promotion/internal/consumer/late_events_pg_test.go:88`, `contexts/ai/recsys/tests/test_late_events.py:106` |
| DL-5 | `listing` keeps a SHA-256 without a key for 14 days and refuses new shop data of that seller | `contexts/catalog/listing/internal/store/erased_seller.go:16`, `contexts/catalog/listing/internal/listing/sweeper.go:66` | `TestAnErasedSellerStoresNoNewShopData` `contexts/catalog/listing/internal/store/erased_seller_pg_test.go:58`, `TestAMarkIsDeletedAfter14Days` `contexts/catalog/listing/internal/store/erased_seller_pg_test.go:145` |
| DL-5 | No database backup exists. The old cluster stack that had a daily backup job was removed | `docs/architecture/SECURITY_AND_RELIABILITY.md`, section 4 | none |
| DL-6 | The erasure deletes rows only; the storage client of the listing service has no delete call | `contexts/catalog/listing/internal/store/seller_erasure.go:11`, `contexts/catalog/listing/internal/objects/storage.go:68` | public read: `TestUploadedImageIsPubliclyReadable` `contexts/catalog/listing/internal/objects/storage_integration_test.go:130`; image after an erasure: none |
| DL-6 | An order line stores the address of the image | `contexts/ordering/order/internal/store/migrations/0001_initial.up.sql:65` | read only |
| DL-7 | A refused run writes nothing; online rows end after 48 hours; an accepted run removes erased users | `contexts/ai/featurestore/featurestore/job.py:104`, `contexts/ai/featurestore/featurestore/settings.py:48`, `contexts/ai/featurestore/featurestore/online.py:34` | `contexts/ai/featurestore/tests/test_erasure_reconcile.py:28`, `contexts/ai/featurestore/tests/test_refused_run_visibility.py:68` |
| DL-8 | Datasets and daily snapshots hold `user_key`, with consent only, and nothing deletes old files | `contexts/ai/featurestore/featurestore/dataset.py:73`, `contexts/ai/featurestore/featurestore/job.py:48` | `contexts/ai/featurestore/tests/test_consent_filter.py:105`; old files stay: none |
| DL-8 | A model artifact holds item data only | `contexts/ai/recsys/recsys/registry_client.py:288`, `contexts/ai/recsys/recsys/registry_client.py:57` | `contexts/ai/recsys/tests/test_registry_client.py:101` |
| DL-9 | A hidden review is left out of later datasets; the weight comes from the rating | `contexts/ai/featurestore/registry/sql/als_interactions_v3.sql:54`, `contexts/ai/featurestore/registry/sql/als_interactions_v3.sql:61` | `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py:224` |
| DL-10 | Events and GA4 sessions 13 months | `contexts/analytics/analytics/internal/config/config.go:105` | `TestPurgeTrackingDeletesOldEventsFromTableAndExport` `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go:44`, `TestPurgeTrackingDeletesOldGA4Sessions` `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go:94` |
| DL-10 | Sessions 30 days after they end, login history 180 days | `contexts/identity/identity/internal/config/config.go:146`, `contexts/identity/identity/internal/config/config.go:147` | `TestPurgeSessionsRetentionBoundary` `contexts/identity/identity/internal/store/session_purge_pg_test.go:164`, `TestPurgeLoginHistoryBoundary` `contexts/identity/identity/internal/store/session_purge_pg_test.go:281` |
| DL-10 | Mail records and reset tokens 24 hours after they expire | `contexts/identity/identity/internal/identity/session_sweeper.go:14` | `TestPurgeAccountMailsAndResetTokens` `contexts/identity/identity/internal/store/account_mail_pg_test.go:313` |
| DL-10 | Closed reports: after 730 days reporter and note are blanked, the row stays | `contexts/community/engagement/internal/config/config.go:61`, `contexts/community/engagement/internal/store/report.go:205` | `TestSweepPseudonymisesOldClosedReports` `contexts/community/engagement/internal/store/report_test.go:398` |
| DL-10 | Released and expired voucher holds 30 days; used ones stay | `contexts/growth/promotion/internal/app/app.go:42`, `contexts/growth/promotion/internal/store/reservation.go:390` | `TestVoucherReservationPurgeRemovesOldReleasedAndExpired` `contexts/growth/promotion/internal/app/run_test.go:323` |
| DL-10 | Released and expired flash-sale holds 30 days | `contexts/growth/promotion/internal/store/flashsale_hold.go:258` | `TestPurgeReleasedAndExpiredHolds` `contexts/growth/promotion/internal/store/flashsale_hold_test.go:383`, `TestPurgeKeepsCommittedHolds` `contexts/growth/promotion/internal/store/flashsale_hold_test.go:417` |
| DL-10 | Ad impressions 30 days, no buyer id in the table | `contexts/growth/promotion/internal/consumer/sweeper.go:43`, `contexts/growth/promotion/internal/store/migrations/0001_initial.up.sql:169` | `TestSweeperPurgesOldImpressions` `contexts/growth/promotion/internal/consumer/sweeper_ad_impressions_test.go:30` |
| DL-10 | Link between a buyer and the Google id 30 days, sent orders 90 days | `contexts/analytics/analytics/internal/ga4relay/mapping.go:22`, `contexts/analytics/analytics/internal/ga4relay/ledger.go:11` | `TestMappingExpiresAfter30Days` `contexts/analytics/analytics/internal/ga4relay/mapping_test.go:136` |
| DL-10 | No purge for orders, order reservations, chat, notifications, view history, subscriptions, referrals, consents, disputes, audit | grep for `DELETE FROM` in the services: only the erasure and user actions touch these tables | grep |
| DL-11 | Error topics 7 days on the cluster; the local stack sets no value | `infra/gitops/platform/infra/redpanda.yaml:132`, `infra/compose/services.yaml:38` | `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py:514` |
| DL-11 | The Google id is removed without consent, other records pass unchanged | `contexts/analytics/analytics/internal/events/redacting_dlq.go:47` | `TestRedactingDLQBlanksGAClientIDWithoutConsent` `contexts/analytics/analytics/internal/events/redacting_dlq_test.go:69` |
| DL-11 | Only published outbox rows are purged | `packages/go/pkg/outbox/store.go:99` | `TestPurgeDeletesOnlyOldPublishedRows` `contexts/catalog/listing/internal/store/outbox_relay_test.go:295` |
| DL-12 | What is stored, and the limits 7 days, 5 per day, 50 in all | `contexts/growth/referral/internal/store/migrations/0001_init.up.sql:7`, `contexts/growth/referral/internal/config/config.go:19`, `contexts/growth/referral/internal/config/config.go:15`, `contexts/growth/referral/internal/config/config.go:16` | e2e `e2e/tests/e2e/features/referral/referral_reward.feature:11` |
| DL-12 | The sign-up date and the date of the first completed order are stored for every account, not only for invited ones | `contexts/growth/referral/internal/store/attribution_pg.go:83`, `contexts/growth/referral/internal/store/attribution_pg.go:197` | read only |
| DL-12 | The code is part of the sign-up event; a personal voucher names its owner | `contracts/platform/identity/v1/identity.proto:675`, `contexts/growth/promotion/internal/store/migrations/0001_initial.up.sql:18` | read only |
| DL-12 | The inviter sees a count and the rewards, no name | `contracts/platform/referral/v1/referral.proto:133`, `contracts/platform/referral/v1/referral.proto:79` | read only |
| DL-12 | A held reward shows both account ids, order, shop, amount, signals and a note to an admin | `contexts/growth/referral/internal/rpc/review.go:21`, `apps/admin/src/features/admin/ReferralRewardsView.tsx:53` | `TestAFirstOrderInTheInvitersShopIsHeld` `contexts/growth/referral/internal/store/held_rewards_test.go:100` |
| DL-12 | The invite link of an erased user stays with the code; only its owner is cleared | `contexts/growth/referral/internal/store/postgres.go:211` | read only |
| DL-13 | Four signals: own shop, 3 orders in one shop, 5 sign-ups in 24 hours, order below the reward | `contexts/growth/referral/internal/store/hold.go:27`, `contexts/growth/referral/internal/config/config.go:17`, `contexts/growth/referral/internal/config/config.go:18` | `TestEachSignalIsFoundAtItsLimitAndNotBelow` `contexts/growth/referral/internal/store/hold_signals_test.go:21` |
| DL-13 | Referral stores no address, device or IP | `contexts/growth/referral/internal/store/migrations/0001_init.up.sql:38` | read only |
| DL-14 | Login by phone or by a confirmed email; no code checks that the phone belongs to the person | `contexts/identity/identity/internal/identity/login_id.go:41`, `contexts/identity/identity/internal/store/migrations/0005_phone_login.up.sql:6` | `apps/buyer/src/features/auth/actions.test.ts:236`; the missing check: read only |
| DL-14 | The sign-up form asks for an email; links live 24 hours and 15 minutes | `apps/buyer/src/features/auth/actions.ts:131`, `contexts/identity/identity/internal/identity/account_email.go:22`, `contexts/identity/identity/internal/identity/password_reset.go:14` | `TestRegisterWithEmailWritesOneMailAndOneEventWithoutTheAddress` `contexts/identity/identity/internal/identity/account_email_test.go:130`, `TestResetPasswordHashesOnlyForALiveToken` `contexts/identity/identity/internal/identity/password_reset_test.go:269` |
| DL-14 | Mock sender only; its mails are deleted after 24 hours | `contexts/messaging/notification/internal/app/app.go:41`, `contexts/messaging/notification/internal/store/mock_mails.go:18` | `TestMockMailsStoreAndPurge` `contexts/messaging/notification/internal/store/mock_mails_pg_test.go:32` |
| DL-15 | What the export holds | `contexts/identity/identity/internal/rpc/export.go:94` | `TestExportMyDataListsAllRecords` `contexts/identity/identity/internal/rpc/export_test.go:136` |
| DL-15 | No audit event, one log line with counts, no password asked | `contexts/identity/identity/internal/rpc/export.go:199` | `TestExportMyDataLogsNoPersonalData` `contexts/identity/identity/internal/rpc/export_test.go:435` |
| DL-16 | Files of rejected and replaced submissions go after 90 days, the record stays; accepted and unreviewed ones are not swept | `contexts/identity/verification/internal/app/app.go:35`, `contexts/identity/verification/internal/retention/sweeper.go:123` | `TestScenarioRejectedDocumentsAreDeletedAfter90Days` `contexts/identity/verification/internal/retention/sweeper_test.go:97`, `TestScenarioSupersededDocumentsAreDeletedAfter90Days` `contexts/identity/verification/internal/retention/sweeper_test.go:139`; accepted and unreviewed: none |
| DL-16 | Each view is audited first, the link lives 5 minutes | `contexts/identity/verification/internal/rpc/verification.go:219`, `contexts/identity/verification/internal/verification/verification.go:25` | e2e `e2e/tests/e2e/features/admin/kyc_queue.feature:8` |
| DL-16 | A payout needs a verified seller | `contexts/payment/payment/internal/app/app.go:100` | `contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go:127` |
| DL-17 | Google scripts load only after consent to analytics and with a container id | `apps/buyer/src/lib/analytics/destinations/gtm.ts:96`, `apps/buyer/src/lib/analytics/destinations/gtm.ts:137` | `apps/buyer/src/lib/analytics/destinations/gtm.test.ts:46`, `apps/buyer/src/lib/analytics/destinations/gtm.test.ts:121` |
| DL-17 | Consent to marketing also grants the advertising signals of Google | `apps/buyer/src/lib/analytics/destinations/gtm.ts:100` | `apps/buyer/src/lib/analytics/destinations/gtm.test.ts:46` |
| DL-17 | The browser gets a keyed hash of the account id for Google | `apps/buyer/src/lib/analytics/ga4/userId.ts:15` | `apps/buyer/src/app/api/analytics/identity/route.test.ts:100`, `apps/buyer/src/app/api/analytics/identity/route.test.ts:108` |
| DL-17 | The relay sends order id, amount, items, time and client id | `contexts/analytics/analytics/internal/ga4relay/relay.go:275` | `TestRelay_PayloadCarriesNoPersonalData` `contexts/analytics/analytics/internal/ga4relay/relay_test.go:387` |
| DL-17 | A refusal reaches the relay with the next tracking event | `contexts/analytics/analytics/internal/ga4relay/mapping.go:78` | `TestMappingDeniedConsentDeletesMapping` `contexts/analytics/analytics/internal/ga4relay/mapping_test.go:95` |
| DL-17 | The erasure deletes the mapping; no call asks Google to delete (grep for `userDeletion`: nothing) | `contexts/analytics/analytics/internal/ga4relay/mapping.go:96` | `TestRelayErasureDeletesClientMapRow` `contexts/analytics/analytics/internal/events/relay_erasure_test.go:61`; the missing request: grep |
| DL-17 | The banner names neither Google nor another country | `apps/buyer/src/features/consent/ConsentBanner.tsx:19` | read only |
| DL-18 | Email, phone, card and ID numbers are masked before the model; an ID number only after a keyword | `contexts/ai/ai/app/core/redaction.py:23`, `contexts/ai/ai/app/modules/business/ai_assistant/shopping.py:264` | `contexts/ai/ai/tests/unit/core/test_redaction_llm_input.py:4`, `contexts/ai/ai/tests/unit/core/test_redaction_llm_input.py:29` |
| DL-18 | The reply suggestion for sellers uses the buyer's message | `contexts/ai/ai/app/modules/business/ai_assistant/copilot.py:39` | read only |
| DL-18 | Temporary chat 30 minutes | `contexts/ai/ai/app/core/config/ai.py:56` | default read only |
| DL-18 | Traces carry a keyed hash of the account id | `contexts/ai/ai/app/modules/ai/llm/langfuse.py:155` | `contexts/ai/ai/tests/unit/modules/test_llm_langfuse.py:225` |
| DL-18 | Our tables drop real conversations after 90 days; in Langfuse only the human scores are deleted | `contexts/ai/eval/internal/config/config.go:30`, `contexts/ai/eval/internal/store/purge.go:76` | `TestRetentionBoundary_EO09` `contexts/ai/eval/internal/retention/sweep_test.go:213`; the trace in Langfuse: none |
| DL-18 | Reliability per labeller, shown under a pseudonym | `contexts/ai/eval/internal/store/reliability.go:24` | `TestPseudonymStable_EJ10` `contexts/ai/eval/internal/writeback/pseudonym_test.go:15` |
| DL-18 | A vote is stored only with consent to analytics | `contexts/ai/eval/internal/rpc/feedback.go:89` | `TestWithoutConsentNothingStored_ER10` `contexts/ai/eval/internal/rpc/feedback_test.go:123` |
| DL-19 | Actor, action, target and free text; the audit service has no purge; the erasure empties the free text about the erased account (`erase-staff-notes`); a report decision keeps the reporter id for that alone, shown to nobody, removed on erasure or after 730 days | `contexts/audit/audit/internal/events/erasure.go`, `contexts/audit/audit/internal/store/store.go`, `contexts/audit/audit/internal/audit/audit.go`, `contexts/audit/audit/internal/config/config.go` | `TestErasingAnAccountEmptiesTheNotesInTheAuditTrail` `contexts/audit/audit/internal/store/erase_notes_pg_test.go`; `TestNoAnswerShowsTheReporterKeptForErasure` `contexts/audit/audit/internal/rpc/reporter_hidden_test.go:12`; `TestTheReporterLeavesTheTrailAfterTheTerm` `contexts/audit/audit/internal/store/forget_reporters_pg_test.go:13`; no purge: none |
| DL-19 | Only an admin reads it | `edge/gateway/internal/edge/policy.go:37` | `TestQueryAuditLogAdminOnly` `contexts/audit/audit/internal/rpc/audit_test.go:215` |
| DL-20 | Status, reason code and end date on the account; the note only in the audit log | `contexts/identity/identity/internal/identity/enforcement.go:124` | `contexts/identity/identity/internal/identity/enforcement_test.go:55` |
| DL-20 | The erasure clears the status reason | `contexts/identity/identity/internal/store/account_deletion.go:152` | `TestEraseDueErasesDueAccount`, see DL-5 |
| DL-20 | A suspension ends by itself, at a login or in the hourly sweep | `contexts/identity/identity/internal/identity/suspension_sweep.go:15` | `TestLoginLiftsExpiredSuspension` `contexts/identity/identity/internal/identity/enforcement_test.go:677` |
| DL-20 | A suspended or banned user cannot log in or refresh | `contexts/identity/identity/internal/identity/auth.go:380`, `contexts/identity/identity/internal/identity/refresh.go:114` | `TestRefreshBannedPermissionDeniedRevokes` `contexts/identity/identity/internal/identity/refresh_enforcement_test.go:46` |
| DL-21 | A session stores IP and device | `contexts/identity/identity/internal/store/migrations/0001_init.up.sql:48` | e2e `e2e/tests/e2e/features/auth/session_revocation.feature:20` |
| DL-21 | Failed logins are counted under a keyed hash of what was typed; the row goes 24 hours after the last failure or at a login | `contexts/identity/identity/internal/identity/login_backoff.go:22`, `contexts/identity/identity/internal/identity/session_sweeper.go:15` | `TestPurgeLoginThrottle` `contexts/identity/identity/internal/store/login_throttle_pg_test.go:87` |
| DL-21 | The log search of the local stack keeps 24 hours; no other environment sets a limit | `infra/observability/loki/loki.yaml:36` | `infra/observability/tests/test_log_search_files.py:33` |
| DL-21 | Logs carry a keyed hash of the account id | `packages/go/pkg/logx/logx.go:69` | `TestHandlerLogsPrincipalFingerprintNotRawID` `packages/go/pkg/logx/logx_test.go:101` |
| DL-21 | The AI service logs the masked question and the masked chat message | `contexts/ai/ai/app/modules/business/ai_assistant/shopping.py:265`, `contexts/ai/ai/app/modules/business/ai_assistant/copilot.py:41` | none |
| DL-21 | The admin id of a flash sale is kept 24 hours | `contexts/growth/promotion/internal/store/flashsale_campaign.go:22` | `TestPurgeIdempotency_KeyIsScopedPerAdminAndExpires` `contexts/growth/promotion/internal/store/flashsale_campaign_test.go:491` |
| DL-22 | Neither report has a minimum group size; both are for admins | `contexts/analytics/analytics/internal/rpc/reports.go:74`, `contexts/analytics/analytics/internal/rpc/reports.go:118` | grep |
| DL-23 | Up to 50 orders on one print page, with name, phone and address | `apps/seller/src/features/seller/domain/bulkShip.ts:3`, `apps/seller/src/features/seller/OrderDetailView.tsx:228` | `apps/seller/src/features/seller/domain/bulkShip.test.ts:23` |
| DL-23 | The page writes no log and no audit event | `apps/seller/src/app/seller/orders/print/page.tsx:28` | none |
| 4.1 | The name beside a new review or message is the display name, else a neutral word | `contexts/community/engagement/internal/rpc/reviews.go:32`, `contexts/messaging/chat/internal/rpc/chat.go:178` | read only |

## 3. Claims to read again when a package is merged

| Package | Where |
|---|---|
| M4, a seller in debt cannot delete | PL-1 (a negative wallet does not refuse), DL-5 |
| M8, claims on cash-on-delivery returns | PL-2 (last two rows of the time table), PL-1 (a settled return refuses the seller's deletion for 7 days), PL-4 and DL-5 (seller flags), DL-19 (new audit action), DL-20 |
| K8b to K8f, xu at checkout | PL-5 to PL-8: move each "Dự định" into "Hiện nay". PL-2 (returns with xu), PL-4, DL-5 and DL-10 (new tables), table 4.2 |
| K16, addresses by codes | DL-4 (city becomes a code), PL-4 and DL-5 (what is masked in an order), DL-15, DL-23 |

## 4. Cases without a proving test, for the common run

Run each once with a test user on the common environment. Use a short `ACCOUNT_DELETION_CANCEL_WINDOW`.

1. DL-1: refuse everything while signed in, open a product, search. Read `localStorage`, `sessionStorage` and the stored event. Expected: both ids exist; the event has the account id, no Google id and consent false.
2. DL-1: the retention report counts an account that refused.
3. DL-2: accept, browse, refuse. Expected: the first events are still in the warehouse; a `_ga` cookie set by hand is still in the browser.
4. PL-1: request the deletion with a negative wallet. Expected today: accepted. After M4: refused. `TestRequestAccountDeletionWalletDebtBlocks` of M4 replaces this case.
5. PL-4: the reason of a refund is still readable after the buyer's erasure.
6. DL-5: image links of a review and the `resolution` of a dispute after the erasure of the author.
7. DL-6: open the address of a listing image after the seller's erasure. Expected: the image loads.
8. DL-8: the training file of the day before still has the id of the erased user.
9. DL-16: a submission that is accepted, and one that nobody reviewed, both older than 90 days, keep their files.
10. DL-18: the trace in Langfuse after the user's erasure (only with the profile `langfuse`).
11. DL-19: the audit entry of an erased user keeps the id and the note.
12. DL-21: the log of the AI service shows a masked question.
13. DL-23: printing leaves no audit entry.

## 5. Questions that later packages add

The design of these packages already names a question. Add it when the package is built, not before.

| Package | Question |
|---|---|
| K2, K5 | Data sent to a real payment provider |
| K14 | Sending identity documents to a vendor |
| P6 | Sending product photos to a model provider |
| P7 | Consent and wording for reminder emails |

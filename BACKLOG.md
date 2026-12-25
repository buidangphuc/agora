# Backlog

Open points that no active plan covers. Planned work is in `plans/<id>/` and `openspec/changes/<id>/`, not here.

- One line per point. A point that is done or no longer wanted is deleted; git history keeps it.
- A point waits until its trigger happens. Then it becomes an OpenSpec change.
- Ids are labels. `P`, `S`, `X` and `C` ids come from the review of 2026-12-23, `N` ids are newer. N-25 is taken by package K16. The next free one is N-35.
- The first product review is at the local git tag `archive/pm-review-2026-10`.

## Points

Every other point is planned in `plans/after-track-d/backlog.md` since 2026-12-24. The designs of the points below are there too, except for N-14 to N-19 and N-26 to N-34, which have no design yet.

| Id | Point | Owner | Trigger |
|---|---|---|---|
| P2-Q29 | Connect a real payment provider and compare its records with ours every day (package K5). The flow with a mock provider is planned. | Owner | A merchant account exists. |
| P2-Q28 | Check identities with a real eKYC vendor. An admin reviews the documents by hand today. | Owner | The owner decides to launch to the public. |
| P2-Q15 | Magic Listing reads the product photo (package P6). Prices from comparable listings are planned. | Owner | The ai service gets a model that reads images, and about 30 real product photos exist to judge it. |
| P2-Q26 | Rank search results with a model learned from impressions and clicks. | Owner | Real buyers search every day and their clicks are recorded. |
| P2-Q36 | Send reminders outside the app (flash sale, check-in, abandoned cart), by email first. | Owner | The password reset mail works and the owner has a real sender account. |
| N-01 | Mobile app. The contract, tokens and validation can be shared; the screens cannot. | Owner | The owner decides to build one. Start with a trial of login, session refresh and one listing page. |
| N-14 | Separate switches for the shopping assistant and for each payment method. Today only checkout and flash sale can be turned off without a deploy (`checkout-enabled`, `flash-sale-enabled`). | Owner | A real payment provider or a real language model is to be connected. |
| N-15 | Rotate the JWT signing key without a break. ADR-0006 describes a key set that lists the old and the new key, but identity publishes only the key it signs with. | Owner | The owner plans a public launch, or the key must be replaced. |
| N-16 | A limit on what the AI may cost per day, in money. Today the chat has a limit per user in replies, and nothing adds up the cost. | Owner | A real language model is to answer buyers (package C7). |
| N-17 | Show which searches return nothing, and how often. The search report counts only searches that showed a result. | Owner | Real buyers search every day. |
| N-18 | Measure how fast the pages load and respond for real visitors (LCP, INP, CLS). | Owner | The owner plans a public launch. |
| N-19 | Delete old carts and uploaded images that no listing uses. Nothing removes them today. | Owner | The tables or the bucket grow noticeably, or a retention period is set. |
| N-26 | Events of an erased user that arrive late create data again in promotion, referral and recsys. Remember erased users by a keyed hash, as analytics and eval do, and decide how long. | Owner | The owner decides. |
| N-27 | A variant price has no maximum; the listing price ends at 1,000,000,000,000. Proposed: the same maximum, and a limit for the quantity. | Owner | The owner decides. |
| N-28 | When a user is erased, the favourite count of a listing and the helpful count of a review keep their part. Proposed: keep it and say so in the spec. | Owner | The owner decides. |
| N-29 | The admin users page shows an erased account as active. Proposed: a label "Đã xóa" and no status form. | Owner | The owner decides. |
| N-30 | eval cannot read the export of analytics: it wants a column `action` and an event `card_click` that nothing writes. Which event is a click on a card of the assistant? | Owner | The owner decides. |
| N-31 | The recall of the two-tower model is measured with features that contain the held-out data (0.156 against 0.063 on synthetic data). Proposed: a split by time; old champions are then not comparable. | Owner | The owner decides. |
| N-32 | The forecast uses a higher safety factor below a service level of 0.90 than at 0.90. Proposed: refuse such a level. | Owner | A caller sends a service level. |
| N-33 | The assistant does not read a budget written as "1tr2", "1 triệu 200 nghìn" or "1.500k". | Owner | A real language model is to answer buyers. |
| N-34 | RequestAccountDeletion checks the password before the lock, so a password replaced at that moment can still schedule the deletion. The owner can cancel it within 48 hours. | Owner | The next change of account deletion. |

## Questions for the DPO and legal

Ask them in one round. The behaviour described is what runs today, unless the line says "planned". An answer that changes it becomes an OpenSpec change.

| Id | Question | Owner | Trigger |
|---|---|---|---|
| P1-07, P2-TL-LEGALTEXT, S-67 | Supply the seven legal texts, the operator details (company name, registration number, address, ministry notice) and the consent wording for KYC documents. Input for the writer: the cookie list (P1-09.4) and the purpose of GA4. All are placeholders. A new text also needs a new version, changed in the files and the build arguments together. | Legal | The owner plans a public launch. |
| P1-15 | Supply the list of prohibited goods. The listing filter (`terms.txt`) and the legal page must use the same list. The filter has a small list of our own today. | Legal | The owner plans a public launch. |
| P2-TL-LAW.1 | Which law applies, Decree 13/2023 or the 2026 data protection law, and what is the deadline to answer a user's request? The 72 hours in our notes were never checked. An account is erased after a 48-hour cancel window. | Legal | The owner plans a public launch. |
| P2-TL-LAW.2 | Events of visitors who refused or gave no consent are still stored, without the GA client id, and counted in total reports. May we do that, or must collection stop? | DPO | The owner plans a public launch. |
| P2-TL-LAW.3 | Withdrawing consent does not delete the events collected before. Only account deletion treats those. Is that enough? | DPO | The owner plans a public launch. |
| P2-TL-LAW.4 | Account deletion treats each store differently. Does each case count as erasure? (a) Warehouse events and order facts get a random name. (b) Reviews, questions, answers and disputes get the fixed id `erased`; the text of reviews, questions and answers stays. (c) Chat blanks the text and name of the user's messages, but messages and threads keep the original user id. (d) Orders, returns, payouts, the wallet ledger, vouchers and their use, seller plans, campaigns, consent records, referrals and referral rewards keep the original user id; address, phone, return reason and bank account are masked. Also, how long may we keep the hashed mark that a user was erased? | DPO | The owner plans a public launch. |
| P2-TL-LAW.5 | How many years must orders, the ledger, payouts and consent records be kept after an account is deleted? And how long may chat and referral records stay? All these rows keep the original user id, and there is no limit today. | Legal | The owner plans a public launch. |
| P2-TL-LAW.6 | KYC documents: verified ones are kept while the account exists and deleted with it, rejected or replaced ones are deleted after 90 days. Is that right, or must verified ones be kept longer? | DPO | The owner plans a public launch. |
| P2-TL-LAW.7 | Must we log it when a user exports their data? We do not. | DPO | The owner plans a public launch. |
| P2-TL-LAW.8 | Old training files and model artifacts keep the original id of an erased user. May they stay, and for how long? | DPO | The owner plans a public launch. |
| P2-TL-IMAGES | Images of an erased seller's listings stay in storage. Must they be deleted? If so, the listing service deletes them when it erases the seller. | DPO | The owner plans a public launch. |
| P1-10 | Audit records keep user ids and free-text reasons after account deletion, with no time limit. Confirm that they stay and give a period. A purge job follows the answer. | DPO | The owner plans a public launch. |
| X-46 | If a feature run is refused, the recommendation data of an erased user can stay online for up to 48 hours. Is that acceptable? A stricter rule needs a spec change and a small code change. | DPO | The owner plans a public launch. |
| P1-09.1 | Confirm the retention periods: raw tracking events and GA4 sessions 13 months, tracking and listing records that cannot be decoded 7 days (kept as they came, so they may hold personal data), sessions 30 days after they end, login history 180 days, listing reports 2 years, stock and voucher holds 30 days, ad impressions without a buyer id 30 days. Lapsed seller plans have no limit yet; we proposed 12 months. | DPO | The owner plans a public launch. |
| P1-09.2 | Records that cannot be processed go to error topics for 7 days and can hold personal data, for example a buyer id. Is that acceptable? | DPO | The owner plans a public launch. |
| P1-09.3 | May we send purchases to Google Analytics, outside Vietnam, for buyers who accepted analytics? A withdrawal can reach the sender a short time after a purchase. | DPO | Real GA4 keys are requested. |
| P1-09.4 | Do these cookies count as strictly necessary: login (`session`, `agora_refresh`, 30 days), sign-up signal (`agora_auth_evt`, 60 seconds), referral code (`agora_ref`, 7 days)? They are set without asking. | DPO | The owner plans a public launch. |
| P1-09.5 | Basis for keeping who invited whom, the referral code in events and the owner of a personal voucher, used to limit fraud. | DPO | The owner plans a public launch. |
| P1-09.6 | Basis for the records of suspensions, bans and disputes, which hold notes written by an admin. | DPO | The owner plans a public launch. |
| P1-09.7 | Basis for the IP address and device in the session list, for hashed user ids in logs, and for admin ids on campaign records. | DPO | The owner plans a public launch. |
| P1-09.8 | Assistant quality: retention of labels on real conversations (90 days), scores that rate each labeller, and buyer votes linked to analytics consent. Conversations go to Langfuse once a real model answers. | DPO | A real language model is to answer buyers, or people are to label real conversations. |
| P1-09.9 | Reviews hidden by an admin can remain in training files built before that. May they stay until the next build? | DPO | The owner plans a public launch. |
| P1-09.10 | The product page reads the city of the buyer's default address to show the shipping fee. It is not stored. Is a notice needed? | DPO | The owner plans a public launch. |
| P1-09.11 | Basis and privacy text for the account email address, used for verification and password reset (planned). | DPO | A real email sender is to be connected. |
| P1-09.12 | Admin reports on experiments and retention show groups of any size. Is a minimum group size needed? | DPO | Real users appear in these reports. |
| P1-09.13 | A seller can print the name, phone and address of up to 50 buyers on packing slips. Is a rule for keeping or logging them needed? | DPO | The owner plans a public launch. |

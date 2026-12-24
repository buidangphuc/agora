# Backlog

Open points that no active plan covers. Planned work is in `plans/<id>/` and `openspec/changes/<id>/`, not here.

- One line per point. A point that is done or no longer wanted is deleted; git history keeps it.
- A point waits until its trigger happens. Then it becomes an OpenSpec change.
- Ids are labels. `P`, `S`, `X` and `C` ids come from the review of 2026-12-23, `N` ids are newer. The next free one is N-11.
- The first product review is at the local git tag `archive/pm-review-2026-10`.

## Points

| Id | Point | Owner | Trigger |
|---|---|---|---|
| P2-Q29 | Connect a real payment provider (VNPay, MoMo or ZaloPay) with its callback and reconciliation. All money is mock today. | Owner | A launch date is set and a merchant account exists. |
| X-35 | Checkout offers every payment method of the enum, because no call lists the enabled ones (G6 in `docs/frontend/gaps.md`). | Engineer | Work on a second real payment method starts. |
| P2-Q28 | Check identities with a real eKYC vendor. An admin reviews the documents by hand today. | Owner | The owner decides to launch to the public. |
| P2-Q30 | Decide what coins (xu) are for and which service owns them. Buyers earn coins in two separate ledgers and cannot spend them. The smallest honest step is to turn released coins into a voucher. | Owner | The owner wants buyers to spend coins, or wants to remove them. |
| P1-42 | Referral admin screens, reward notifications and anti-fraud signals. | Owner | The purpose of coins (P2-Q30) is decided. |
| P1-34 | Limit how many flash-sale items one buyer can take. | Owner | A campaign needs a limit, or a few buyers empty the flash-sale stock. |
| P2-Q35 | Let sellers edit price and stock of many products at once, inline in the product table, not by CSV. | Owner | Sellers complain that editing products one by one takes too long. |
| C-15 | A click on an ad by a logged-out visitor is charged, so a seller can spend a rival's budget. Each click token is charged once and expires after 30 minutes. | Owner | Real billing for ads is planned, or a campaign shows far more clicks than usual. |
| P2-Q15 | Magic Listing should read the product photo and take prices from comparable listings. It uses text rules today and ignores the image. | Owner | The owner picks it as the next AI feature, or the ai service gets a model that reads images. |
| P2-Q26 | Rank search results with a model learned from impressions and clicks. | Owner | Real buyers search every day and their clicks are recorded. |
| P2-Q36 | Send reminders outside the app (flash sale, check-in, abandoned cart), by email first. | Owner | The password reset mail works and the owner has a real sender account. |
| P2-Q33 | Show in the admin app how many visitors accept personalisation. First decide what to divide by, because visitors who refuse may not be counted. | Owner | Real visitors exist and somebody will act on the number. |
| P1-31 | Count sign-ups from the `UserRegistered` event instead of a browser beacon, which can be forged. | Engineer | A paid campaign or growth review needs a sign-up number that can be trusted. |
| P1-13 | Show a hidden review again, seller replies, review editing and a text filter. Unhide needs a new call and event, because analytics treats a hidden review as final. | Owner | An admin hides a review by mistake, or sellers ask to reply. |
| C-20 | Buyers save a public voucher to their account, and a new seller gets a default shop name. | Owner | The owner asks for either one. |
| P1-47 | Delete a platform voucher. An admin can only stop it today. | Owner | An admin asks for it, for example because stopped vouchers fill the list. |
| N-01 | Mobile app. The contract, tokens and validation can be shared; the screens cannot. | Owner | The owner decides to build one. Start with a trial of login, session refresh and one listing page. |
| S-08 | Chat messages are not pushed live: nothing publishes to the gateway event stream, so the app polls. Then consume `chat.events` in the gateway, or delete the endpoint. | Owner | Users complain about chat delay, or the mobile app (N-01) is decided. |
| S-54 | Share links never expire and nobody can list or delete them, and logged-out visitors can create them. Reuse one row per creator, target and campaign tag, and never purge referral links. | Engineer | The `share_links` table grows fast, or somebody abuses short links. |
| S-47 | `RefundPayment` sends no event with the refunded amount. Buyers are notified from order events. Amend ADR-0009 when this is built. | Engineer | A screen starts to call `RefundPayment`, or a finance report needs refunded amounts. |
| P2-TL-CREATEAFTER | A seller whose account was erased can still create a listing until the access token ends. Keep a hashed mark of erased sellers in the listing service. | Engineer | The owner decides to launch to the public. |
| P1-41 | The referral and new-user voucher work was merged without a recorded privacy review. Run the privacy reviewer on referral and promotion. | Engineer | The DPO round below starts, or the first real user signs up. |
| C-14 | A listing indexed while the model or the ai service is down stays without its vector or tags until its next event. Keyword search still finds it. | Engineer | Search by meaning runs on a real model, or listings stay marked `vector_pending` or `tags_pending` after an outage. |
| C-19 | Ranker training also evaluates session features (channel, campaign), but the serving ranker cannot take them, so the result is never used. | Engineer | Visitors arrive from real campaigns and the serving ranker is about to accept more features. |
| C-21 | A slow request cannot be followed from the gateway into the ai service, because the trace context is not passed on. | Engineer | The first incident where the slow step between the gateway and the ai service cannot be found. |
| S-09 | An outbox row that can never be sent is parked, and there is no command to requeue it and no alert. The Go SDK has the call (`packages/go/README.md`). | Engineer | A log or the `outbox.rows` metric shows a parked row, or the first shared environment is set up. |
| S-13 | Republishing an old `PUBLISHED` record by hand puts a deleted listing back into the follow feed. Ignore events older than the deletion, as search does. | Engineer | Somebody replays part of `listing.events` into engagement, or a follower sees a deleted listing. |
| P1-50 | The one-off `listing-replay` job never ends if the topic has offset gaps at its end. Stop at the end offset, or after a time without records. | Engineer | `listing_replay.go` is edited, `listing.events` gets compaction or transactions, or the job hangs. |
| P2-AN-HARDEN | The analytics warehouse inserts events one row at a time. | Engineer | The analytics consumer falls behind its topic. |
| N-02 | The endpoint that starts a GA4 import asks for no token. Only the internal network can reach it. | Engineer | The first shared environment is set up. |
| N-08 | A daily GA4 import that fails is only logged. The next run imports its own day, so the failed day stays missing until somebody starts its import by hand. Retry it, or import every missing day. | Engineer | A real GA4 export is connected. |
| P2-AN-LONG | `ListingForm.tsx`, `agora_env.py` and `llm_fake/server.py` are 700 to 1,350 lines long. | Engineer | Somebody adds a feature to one of them. Split that file first. |
| N-03 | The web apps, the gateway and the ai service do not share one request id in their logs. | Engineer | A bug crosses these tiers and the logs cannot be matched. |
| N-04 | The seller revenue chart cuts days at midnight UTC, which is 07:00 in Vietnam. | Engineer | A seller asks why the revenue of a day is wrong, or the revenue query is edited. |
| N-05 | About 30 e2e files wait a fixed time (`wait_for_timeout`) instead of waiting for a condition. | Engineer | One of these step files is edited, or its scenario fails at random. |
| N-09 | Three e2e fakes are left: the listing picture in the chat inbox scenario (upload a real one), the Google tag script with the GA4 endpoint, and the Langfuse endpoint inside `llm-fake`. The model fakes `llm-fake` and `tei-fake` stay on purpose. | Engineer | One of these step files is edited, or a fault gets past the tests because of a fake. |
| X-41 | The first lines of the buyer app's example environment file name a source file that no longer exists. Drop the path from the comment. Agents may not open the file. | Owner | The next time the owner edits that file. |
| S-01 | Every service trusts the caller identity in the request metadata, and the network policies that limit callers are switched off (ADR-0010). Check each `allowFrom` list, add a policy for analytics, then switch them on. | Engineer | The first environment that other people can reach is set up. This must be done before it opens. |
| X-19 | The seller and admin apps are not deployed to the cluster, and the admin address would accept any visitor. Deploy both with secure cookies and an IP allow-list on the admin ingress. | Engineer | The apps are to run on a cluster. |
| S-23 | Name the office or VPN address range that may open the admin app. | Operations | Work on X-19 starts. |
| S-24 | On a cluster the gateway sees the address of the web app instead of the buyer. Setting the three Service names in `TRUSTED_PROXIES` is probably not enough: use the pod address range or a headless Service, and test it there. | Engineer | The apps run on a cluster and login history or rate limits show pod addresses. |
| X-17 | The eval service is not on the cluster, but the gateway points at it, so the labelling screens fail there. | Engineer | Somebody needs the labelling screens on the cluster. |
| X-18 | KYC uploads fail on the cluster: MinIO has no `kyc-documents` bucket and no encryption key. Add the bucket, the encryption setting and the key together. | Engineer | A seller has to verify on the cluster. |
| N-10 | On the cluster the assistant only echoes the question and does not look up products: `CHAT_BACKEND` keeps its default `mock` and RAG is off. | Engineer | Somebody needs the assistant on the cluster. |
| N-06 | `gateway-staging` stays Degraded on the local cluster, because it has no `LOG_KEY_FP_SECRET`. | Engineer | Somebody needs the staging canary. |
| N-07 | Three scenarios of the cluster smoke test cannot pass there: one needs the seeded admin, two connect to the data stores of compose. | Engineer | The cluster smoke test has to be green, for example before a release. |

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
| P1-09.1 | Confirm the retention periods: raw tracking events 13 months (planned), sessions 30 days after they end, login history 180 days, listing reports 2 years, stock and voucher holds 30 days, ad impressions without a buyer id 30 days. Lapsed seller plans have no limit yet; we proposed 12 months. | DPO | The owner plans a public launch. |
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

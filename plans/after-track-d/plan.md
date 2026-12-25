# After Track D: plan for the open backlog and half-settled specs

Status: FINAL, 2026-12-23. Waves 1 to 4 are merged, with the packages that backlog.md pulled into them: T8 change B (PR 153), wave 1 (PRs 154 and 156), wave 2 (PR 161), wave 3 (PR 162), wave 4a (PR 167) and wave 4 (PR 173, 2026-12-25). Still open from wave 1: the deletion of the 26 finished plan folders, which the owner postponed. Wave 5 is next; read its notes in section 4 first. Written against `refactor/bounded-contexts` at `9d7f8d5d3`; paths are the ones after Track D, but check them against the current code.
Starts when Track D is merged to `main`. Package details: [packages.md](packages.md). One package is one or more OpenSpec changes; there are no tickets.
Every finding comes from reading code. No defect has been reproduced: each package starts with its red test.

The backlog has its own plan: [backlog.md](backlog.md). It pulls P2 change A into wave 2, P11 into wave 3, K6 into wave 4, C8 into wave 7, K1 into wave 8, and changes some packages below (its section 3). Read it before you start a wave.

## 1. Approved by the owner in chat, 2026-12-23

1. An approved return on an online-paid order that the seller does not refund is refunded by the system after 3 days (M1).
2. When a seller is BANNED, unshipped paid orders are cancelled and refunded. SUSPENDED keeps orders open (M2).
3. Payouts are completed or rejected in a new admin screen (M3).
4. Password reset by email with a mock sender, plus the screens (T1, T2).
5. The recommendation latency number is dropped until real traffic exists; the timeout behaviour stays (T7).
6. One `BACKLOG.md`; finished plan folders are deleted after their live points are copied (D1).
7. Fix the listed bugs: consent in recommendation training (T4), cancelled and refunded orders in revenue and forecast (M5), chat room access (W1), seller time zone and wrong-plan message (W2), mark as read (W3).
8. The Kev experiment will not be run. `decide.py`, its engine, its gate files and the skill steps that call it are deleted; the LLM reviewer verdict stays the gate (T8, change C).

## 2. Approved in the question rounds, 2026-12-23

| Topic | Decision | Package |
|---|---|---|
| Ban | Cancel every unshipped order, including unpaid and cash on delivery | M2 |
| COD return | The seller records the refund made outside the system | M1 |
| COD refund abuse | Two signals: the buyer says no money came, or an unusual share of COD refunds (start: 30 days, at least 5, above 20 %). An admin reviews and applies the penalty; nothing is automatic. The buyer can report an approved COD return left open for 3 days, and has 7 days to report after a recorded refund or a late rejection | M8 |
| Negative wallet | Account deletion is refused while the seller owes money | M4 |
| Late shipment | One reminder, no automatic cancel | M6 |
| Email | Required in the buyer sign-up form | T1 |
| Failed logins | Growing wait, 30 seconds at most, no account lock | T3 |
| Home page | Personal row after flash sale; the other block becomes "Sản phẩm mới", newest first | W6 |
| Notification digest | Option removed | W3 |
| Hidden reviews | Admin screen to hide; no unhide yet | W5 |
| Listing images | 10 MB at most | T6 |
| Code removal | Listing RAG in the AI service, BigQuery warehouse driver, finetune serving half, one-sided events | T8, T5, M7, D5 |
| Search without accents, display names | Build both | W7, T3 |
| Docs and specs clean-up | Build D2 to D7 | D2-D7 |
| Parked ideas | All stay parked | section 5 |

Smaller technical choices are in packages.md under "Decisions". They follow the review's recommendation and were not asked one by one. No open question is left.

## 3. Packages

"Approved" packages carry a decision of section 1 or 2. "Default" packages were approved only as part of the whole plan. If T5 is cut, M5 changes: it assumes T5 has removed the BigQuery driver; without T5, M5 must also cover BigQuery. After any cut, D6 still removes the last `buf.yaml` exception.

| Key | Package | Size | Wave | Basis |
|---|---|---|---|---|
| D1 | One BACKLOG.md, finished plan folders deleted | M | 1 | approved |
| M1 | Every approved return ends: system refund after 3 days, and a recorded end for cash on delivery | M | 1 | approved |
| T4 | Recsys trains only on consented events and visible reviews | M | 1 | approved |
| W1 | Chat and gateway edge: room access, honest threads, bounded streams | M | 1 | approved |
| W2 | Seller app: Vietnam time in marketing forms, correct plan message, KYC reason | S | 1 | approved |
| W3 | Notifications: mark as read, remove the digest option | S | 1, 5 | approved |
| W8 | Web configuration, small duplicates and test evidence | M | 1, 7 | default |
| D3 | Spec proofs and purposes checked by one script | L | 2 | approved |
| M2 | A ban cancels and refunds the seller's unshipped orders | M | 2 | approved |
| M3 | Admin payout queue, with one payout path for sellers | L | 2 | approved |
| T5 | Analytics privacy: retention, erasure in the relay, bad records, consent parser, one warehouse | M | 2 | approved |
| T7 | AI traces: real latency and cost, one central mask, honest latency spec | M | 2 | approved |
| D2 | Architecture docs and ADRs say what the code does | M | 3 | approved |
| M5 | Cancelled and refunded orders correct the order facts | L | 3 | approved |
| T1 | Account email: collect, verify, deliver through notification with a mock sender | L | 3 | approved |
| W5 | Review moderation moves to the admin app | M | 3 | approved |
| W6 | Listing batch read, newest-first feed and home order | M | 3 | approved |
| M6 | Small order fixes for sellers and buyers | M | 4 | approved |
| T2 | Password reset by email, with the screens | M | 4 | approved |
| T6 | Seller uploads and moderation: pinned KYC documents, bounded images, a decision notice | M | 4 | approved |
| T8 | Remove half-built AI parts and record accepted decisions | M | 4 | approved |
| T3 | Account follow-ups: login back-off, automatic lift of suspensions, display name | M | 5 | approved |
| W4 | Voucher refusals as stable codes with Vietnamese text | S | 5 | default |
| W7 | Search: match without accents, one engine for saved searches, product structured data | M | 5 | approved |
| M4 | A seller in debt cannot delete the account | S | 6 | approved |
| M7 | Remove unused promotion events and close small leftovers | M | 6 | approved |
| M8 | Refund claims on cash-on-delivery returns are checked, and abuse reaches an admin | M | 6 | approved |
| D4 | Manifest, e2e and referral page leftovers | M | 7 | approved |
| D5 | Delete events that have only one side | M | 7 | approved |
| D6 | Small wrong settings, names and README lines | M | 8 | approved |
| D7 | GitOps leftovers and one first-deploy checklist | M | 8 | approved |

Sizes: S one package, M one service or a migration, L several services or a contract change.

## 4. Order

From wave 4 on, waves are built with the skill `wave-build`. A wave starts when the one before it is merged and its record is complete. Packages in one wave can be coded in parallel worktrees. Heavy test runs stay one at a time.

**Wave 0 - before track D merges (nothing is committed to the repo)**: D1 (tag step only), OpenSpec drafts of wave 1, kept outside the repo. Track D moves or rewrites every path, and the units are still being moved, so no code, spec, compose or doc edit is free of conflict. Safe now: the local tag archive/pm-review-2026-10 on 1538115c, and draft proposal and delta texts for wave 1 in a scratch folder with the new paths. The e2e screenshot fix (W8 step 1) can be offered to the track D session; if it takes it, drop it here. Never use the heavy-suite slot that track D needs.

**Wave 1 - backlog base and approved bugs**: D1, M1, W1, W2, W3 (change A: mark as read), T4, W8 (screenshot step only). Starts when track D, including td/specfix, is on main. D1 frees the gates from plan folders. The others fix approved bugs in separate places: M1 order service and return screens; W1 gateway chat files, the chat service and buyer chat; W2 marketing forms and date-time.ts; W3A buyer notifications; T4 feature store, recsys and their compose lines; W8 only e2e/tests/conftest.py. No contract deletion. M1 comes first in the order chain M1, M2, M5, M6.

**Wave 2 - ban, payouts, proof gate, analytics privacy, traces**: M2, M3, D3, T5, T7. M2 follows M1 (same sweep and enums). M3 is alone in payment, payment.proto, gateway policy.go and the admin menu. D3 repairs the main specs while the others only write deltas under openspec/changes, and its gate then protects all later waves. T5 must precede M5, because it removes the BigQuery driver that M5 would otherwise extend. T7 is alone in ai, eval, langfuse-setup and modelserve code. Merge and archive the wave 1 changes before D3 starts.

**Wave 3 - account email, order facts, listing reads**: T1, M5, W6, W5, D2. T1 is alone in identity, notification, gateway auth.go, compose, topics and CONTEXT_MAP. M5 needs M1 and M2 (same order events) and T5 (same analytics files). W6 needs W2 and W3A (same seller marketing and buyer notification pages) and is alone in listing. W5 needs the admin menu of M3. D2 needs D1 (docs-sync skill) and must not edit CONTEXT_MAP.md in this wave.

**Wave 4a - built ahead on 2026-12-25** ([record](run/wave-4a.md)): K6, F1 and T8 change A.

**Wave 4 - password reset, seller uploads, small order fixes, AI removals** (merged 2026-12-25, PR 173, [record](run/wave-4.md)): T2, T6, M6, T8 (changes A, B, C, without the README lines). T2 needs T1. T6 follows W6 (listing.proto and listing service) and T1 (notification migrations). M6 needs the seller_enforcement table of M2 and follows M5 in the order service. T8 follows T7 (ai bootstrap), T1 (compose, topics, units.yaml) and D1 and D2 (skills, AGENTS.md). Only T6 adds a notification migration, only T2 an identity one and only M6 an order one. In notification, T2 edits the mail templates, M6 events/order.go and T6 the listing handler.

**Wave 5 - account follow-ups, voucher codes, search, digest**: T3, W4, W7, W3 (change B: digest removal). T3 follows T1 and T2 in identity and W1 in chat, and is alone in compose, GitOps services and CONTEXT_MAP. W4 follows M6 in order.proto and must precede M7 in promotion. W7 follows W5 on the product page and must precede M7, D5 and D6 in search. W3B is alone in notification.proto, buf.yaml and the preferences code; T3 touches only the notification name tests.

Notes before wave 5, from wave 4:

- T3 also refuses a password over 72 bytes at sign-up and at password change, with `INVALID_ARGUMENT` and a message in the forms. `ResetPassword` does it since wave 4; the other two answer `INTERNAL`.
- T3 and K19 (login by phone number or email, in backlog.md) change the same login. T3 keys its throttle by the submitted username and adds a display name, which K19 needs too. Design K19 before T3 is built, or build them together.
- W4 and K17 (closed value lists, in backlog.md) both turn voucher refusals into codes. The branch of K17 has the backend. Compare it with W4 first; W4 may be finished by it.
- Add to step 4 of the skill `wave-build`: after a merge that changes the contract, run `npm run proto` in packages/web/contract. `make proto` makes only the Go stubs.

**Wave 6 - seller debt, promotion events and COD refund abuse**: M4, M7, M8. M8 merges after M7, because both edit order.proto. M4 needs a completed payout (M3) and waits for T1 to T3 in identity. M7 follows W4 in promotion, W7 in search and T1 in topics.txt and redpanda.yaml. M4 is in payment, identity and the buyer privacy screen; M7 is in promotion, referral, search, listing, the buyer welcome panel, the order.proto comments and the order README; M8 is in order, order.proto, audit.proto, the gateway admin policy, the admin cases screen and the buyer return view. M8 shares files with M7 only in order.proto and the order unit, and with M4 none except shared additive files.

**Wave 7 - one-sided events, manifests, web configuration**: D5, D4, W8 (remaining steps). D5 follows T1 to T3 and M4 (identity), T3 (engagement), M7 (referral, buf.yaml, CONTEXT_MAP) and W7 (search write path). D4 follows M3 (rewritten payout_kyc_gate.feature), T6 (size_bytes for uploads) and M7 (promotion entries). W8 follows W6 and M7 on gaps.md and T3 on compose. D4 alone edits apps/buyer/FEATURES.yaml and the listing and promotion manifests.

**Wave 8 - settings, GitOps, final check**: D6, D7. D6 follows W7 and D5 in search, M7 and D5 in referral, and W8 in compose. It also takes the README lines of T8 and every redpanda.yaml edit. D7 then edits only the chart, the other GitOps tests, the runbooks and release.md, so its first-deploy checklist describes the final state. Close with one full e2e run on clean volumes, the update of BACKLOG.md and the deletion of this plan's folder.

### Rules between packages

- order.proto and the order service are edited by M1, M2, M5, M6 and M8 (code) and by W4 and M7 (comments). Do not merge them into one contract PR: each new field needs its own consumer. Fixed merge order: M1, M2, M5, M6, W4, M7, M8. Each package that needs an order migration takes the next number after the merge before it.
- Contract deletions are planned in five packages: M3 (RPC), T2 (response fields), W3B (field and enum), M7 (messages) and D5 (messages). ci_local.sh runs `buf breaking` with FILE rules against the base commit (snapshot scripts/asdlc/ci_local.sh:61-65, platform-core/packages/proto/buf.yaml), so all five turn red without an entry. Use one procedure: a narrow breaking.ignore_only entry in the same PR, removed by the next package that edits buf.yaml, and the last one by D6. The five are in different waves, so buf.yaml never has two editors.
- D4 contradicts M7. D4 proves promotion.service-runtime-hardening with TestKafkaOutageKeepsWriteAndRelaysLater, but that test covers the promotion outbox, which M7 deletes (snapshot team-promotion/internal/app/run_test.go:153, FEATURES.yaml:1798). M7 must remove this entry and the other promotion outbox entries.
- M5 waits for a seller time-zone fix of RevenueBreakdown that no package contains. The approved bug C-04 is only about the two seller forms (W2). RevenueBreakdown groups by strftime(occurred_at) after passing UTC bounds (snapshot team-analytics/internal/query/duckdb.go:69-88). The dependency does not exist.
- M5 adds columns and a parity test for DuckDB and BigQuery, while T5 deletes the BigQuery warehouse. T5 goes first and M5 is DuckDB only.
- M5 and T4 both concern purchases in the feature store. M5 only filters PAID rows in inputs.py, so the values of T4's user_activity@v3 stay the same and no v4 is needed. T4 lands first; M5 checks that features.lock is unchanged.
- W8 and D4 both settle the same six entries of apps/buyer/FEATURES.yaml (S-29), with different target states: W8 says unit-verified and D4 says not-testable. D4 owns them.
- T1 adds the topic identity.events.notification-mail.dlq to topics.txt only. A GitOps test compares that file with the topic job (snapshot platform-gitops/tests/test_config_agreement.py:187), so T1 must also edit infra/gitops/platform/infra/redpanda.yaml.
- redpanda.yaml is edited by T1, M7, D6 and D7. The first three are in different waves; the ACL comment of D7 moves to D6.
- Search has four editors: W7 (mapping, query), M7 (GetListingStock), D5 (removes PartialUpdate and three handlers) and D6 (EMBEDDING_DIM, compose). Order: W7, M7, D5, D6. W7 must not build its new fields on PartialUpdate.
- listing.proto and the listing service: W6 (batch read, index migration), then T6 (size_bytes), then D5 (message deletion).
- identity: T1, T2 and T3 each add a migration; M4 and D5 add none. Order: T1, T2, T3, M4, D5. In notification the migrations come from T1, T6 and W3B, in that order.
- T6 makes size_bytes mandatory for image uploads, and D4 adds new e2e uploads through the same RPC. D4 therefore runs after T6 and sends the size.
- D4 marks payment.payout-requires-kyc automated with payout_kyc_gate.feature, which M3 rewrites when RequestWalletPayout goes. D4 runs after M3 and rereads the scenario name.
- Order README lines are planned by T8 (scopes), M6 (docs-sync) and M7 (stale notes), and the gateway and audit READMEs by T8 and D6. The T8 lines move to D6, which is last.
- CONTEXT_MAP.md is edited by M2, T1, T3, M7, D5 and D6, all in different waves. AGENTS.md is edited by D2, T8, M7 and D6, also in different waves.
- docs/frontend/gaps.md and its test are edited by W6, M7 and W8, in that order.
- After D3 merges, the repo gate rejects a main spec whose VERIFIED BY names a missing test. Later packages that delete or rename tests (T8, M7, D4, D5, W4) must change the proof line in the same PR.
- Shared additive files (FEATURES.yaml, unit READMEs, e2e features, tools/asdlc/floor.yaml) cannot be kept fully separate inside a wave. Rule: merge manifests by entry id, and let only the integrator run `units.py --update-floor`, once per wave.
- M2 cancels every unshipped order of a banned seller, including unpaid online and cash-on-delivery orders (owner decision, section 2). Only paid orders move money.
- T8 departs from the report's first pick for S-44 (enforce order.write). The report's own correction says that pick would refuse every buyer, because no user role holds the scope. Documenting it is right.

### Definition of done for each package

The named red test fails first, then passes. Unit suites of the touched units, `openspec validate --strict`, `spec_sync.py --strict` and `ci_local.sh` pass. The named e2e scenario passes on a feature env. The change is archived.

## 5. Points without a package

D1 copies these to `BACKLOG.md`. Evidence per id: `~/.cache/agora-env/backlog-review-2026-12-23.md` (local file).

### Track D closes these

| Id | Reason |
|---|---|
| P2-AN-E2E | The final full e2e run of track D (step 9) is the evidence. Then tick and archive order-hold-recovery and order-shipment-and-partial-refund, and archive one-local-compose-config if it is still open. |
| X-02 | The code is done; both open tasks wait for the final e2e run of track D. |
| S-22 | Track D step 9 runs the full e2e suite. Record the admin scenarios from that run. The campaign and plan screens have no browser scenario, so note them as unit-verified only. |
| C-06 | The outage fix reaches every Go service with the root module; STATE.md records that this replaces a last SDK tag. Its final e2e must repeat the broker stop. |
| P2-TD-SDKTAG | ADR-0023 records that no tag is made after v1.2.0. The plan file that says otherwise is deleted in D1. |
| P2-TD-UNPROVEN | The full e2e with standing.yaml is Track D step 9. The missing cluster run is one BACKLOG line, labelled unverified. |
| X-01 | All tasks are ticked. Archive it with the other finished changes in the Track D final step, after spec_sync --strict. |
| X-04 | Track D already moved the finished finetune changes to plans/mlops/finetune-openspec. They are deleted with that folder in D1. |
| X-05 | Done on the Track D integration branch (commit 0a2b99ce4): the four finetune specs are in the root tree. |
| X-09 | Done on branch td/specfix (commit 4d9f6412a); it still has to be merged. |
| X-10 | Done on branch td/specfix (commit e2ed26d3b): 512 lines with old package paths fell to 12, six of which are rules that forbid the old layout. The other six are missing tests, repaired under X-08 in D3. |

### Needs legal, the DPO, operations or the owner by hand

| Id | Reason |
|---|---|
| P1-09 | Needs the DPO. Keep one list, `Questions for the DPO`, in BACKLOG.md (docs cluster), started from plans/trust-legal/PR.md and 00-spec.md. Add the new rows from this plan: account email (basis and privacy text), the 13-month retention, and corrupt records on DLQ topics. |
| P1-10 | The interim decision stands: immutable copies are kept. The DPO confirms it and gives a retention period; a purge job follows the answer. |
| P1-15 | Legal must supply the category list used by both terms.txt and the legal page. |
| P2-TL-IMAGES | Ask the DPO with the same list. If images must go, add an object delete to the listing erasure consumer. |
| P2-TL-LAW | Same DPO list as P1-09; ask once, before a launch decision. |
| X-46 | Ask the DPO whether up to 48 h of leftover online keys after a refused run is acceptable. T4 already stops user withdrawals from causing such a refusal; only a broken export still can. A stricter rule needs a spec delta and a small code change. |
| P1-07 | Legal must supply the texts. Same item as P2-TL-LEGALTEXT and S-67; keep one backlog line, with the cookie list and GA4 purpose as input. |
| P2-TL-LEGALTEXT | Legal supplies the texts, operator details and KYC consent wording. Merge with P1-07 and S-67. |
| S-23 | The allowed IP or VPN range must come from operations. Track D already removes the stale paths. COOKIE_SECURE belongs to the change that first deploys these apps. |
| S-67 | Same legal texts as P1-07. It blocks a launch, not current work. When the text lands, change the version in the files and build args together. |
| X-41 | The owner edits the comment, because a hook blocks agents on environment files. W8 hands over the line; it should drop the file path. |

### Parked, with the event that brings it back

| Id | Reason | Comes back when |
|---|---|---|
| C-15 | The present behaviour is specified, money is mock, and each click token is charged once and expires. | Real billing for ads is planned, or the ad statistics show click abuse. |
| P1-34 | A per-buyer flash-sale limit is a new feature nobody needs now. The price reconciliation job is dropped. | A campaign needs a limit, or single buyers empty flash-sale stock. |
| P1-42 | The admin screens, spending and reward notifications depend on what xu is for. Login throttling belongs to the identity work, not to referral. | The owner decides the purpose of coins (same trigger as P2-Q30). |
| P2-Q29 | No launch is planned, and merchant accounts are an outside dependency. | A launch date is set and a merchant account exists. |
| P2-Q30 | Nothing breaks while coins cannot be spent. The likely answer, converting released xu into a voucher, needs an owning service first. | The owner decides what coins are for and which service owns them. |
| P2-Q35 | The owner ruled bulk price and stock edit out of that initiative; it is a wish, not a gap in a spec. | Sellers have catalogues large enough that editing one by one hurts; then build inline edit, not CSV. |
| S-47 | Deviates from the report's pick, because nobody needs the event yet: buyers are notified and facts are corrected from order.events, and no screen calls RefundPayment, the only refund without an order event. | A screen starts using RefundPayment, or a finance report needs applied refund amounts. Amend ADR-0009 at that time. |
| X-35 | G5 needs no work, since the client already reads ErrorInfo reasons; M7 closes that line in the gaps file. G6, a list of enabled payment methods, has no use with the current methods. | A second real payment method is planned (with P2-Q29). |
| C-14 | A real but low-impact gap: keyword search still finds the document, and the next event of the listing indexes it again. | Semantic search runs on a real embedding model, or a count finds documents that stay flagged after an outage. |
| C-19 | The context evaluation cannot publish, so it does no harm; there is no campaign traffic to learn from. | Real sessions with campaign data exist and the serving ranker is about to accept another feature list. |
| C-21 | The README already states the gaps. T7 covers the content risk with one mask; trace context alone helps nobody today. | The first incident that needs one trace across the gateway and the AI service. |
| P1-20 | A real bug, but cluster only, and the GA4 relay has no keys there. The fix is known: read the existing keys back before the put, or use `vault kv patch`. | The first time GA4 keys are put into a cluster Vault; fix it before that. |
| P1-31 | No decision uses these numbers today. | The first paid campaign or growth review that needs a trusted sign-up count; then count UserRegistered from identity.events. |
| P2-Q28 | The payout gate exists; a real eKYC vendor needs a contract. | A decision to launch to the public. |
| P2-Q33 | There are no real visitors, and the denominator is not defined because refusing visitors may not be collected. | Real visitors exist and someone will act on the consent rate. |
| P2-TL-CREATEAFTER | Short window, narrowed by session revocation, and the report's pick is to accept it until launch. | The launch decision; then keep a hashed tombstone in the listing service. |
| S-01 | Cluster only; ADR-0010 already accepts the gap for local use. Keep the single statement in ADR-0010 and name the new token-returning call of T1 there. | Entry condition of the first shared environment: re-check the allowFrom lists, turn NetworkPolicy on, and add one for analytics. |
| X-18 | Cluster only. The bucket and its encryption already work in compose. | The kind cluster is recreated after track D and KYC is to run there; add the bucket, the encryption setting and the KMS key together. |
| C-20 | The October questions are history. Two ideas remain, a saved public voucher and a default shop name; copy only these to BACKLOG.md. | The owner wants buyers to save vouchers, or new sellers to get a default shop name. |
| P1-13 | The report picks unhide first, but it is not small: it needs a new RPC and fact, and analytics and feature store datasets treat review_hidden as final. Nobody needs it before real users. Seller reply, edit and the text filter wait too. | An admin must undo a wrong hide, or the owner asks for seller replies. |
| P1-47 | The Vietnamese copy is approved by the report's default, and SSO exclusion for admin is already decided. Only ingress, Argo, mock audit and voucher hard delete remain, and they need a cluster or a request. | A real cluster is set up for the admin app. |
| P2-Q15 | Photo-aware listing needs a multimodal path and price data from comparable listings. The rules version works, and nobody needs more now. | The owner picks it as the next AI feature, or a multimodal model is available through the ai unit. |
| P2-Q26 | Attribution is done. Learned ranking has no data to learn from. | Enough real search impressions and clicks exist to train and evaluate a ranker. |
| P2-Q36 | The approved password reset work brings the first email sender, as a mock. Reminder messages wait for it and for a real sender account. | The password reset mail is merged and the owner wants reminders outside the app. |
| S-08 | Live push is separate from the access fix. The report's default is to delete the endpoint, but the owner asked for the room check by name and tests for session end use the endpoint, so it stays idle. Polling works. | Chat delay matters to users, or a mobile app is decided. Then consume chat.events in the gateway behind the W1 check, or delete the endpoint. |
| S-24 | The suggested one-line fix would probably not work: the Service name resolves to the Service address, not the pod address. Only a cluster test can prove a fix, and cluster work is deferred. | The apps run on a cluster. Then use the pod CIDR or a headless Service and test the client IP there. |
| S-54 | The gateway already limits creation per caller, and there is no real data to grow. The proposed purge could also break referral invites that were already sent. | The share_links table grows from real use, or link abuse is seen. Then reuse one row per creator, target and utm, and never purge referral links. |
| X-19 | Nothing is deployed. The default is an IP allow-list on the ingress, in the same change that enables both apps. Same topic as S-23 and S-24. | The seller and admin apps are to be deployed to a cluster. |
| P1-41 | The e2e groups were green on 2026-11-06 and erasure was built later. Only the feature and privacy reviews are unproven, and there is no real user data. | The DPO sign-off round (P1-09) or the first real user: run the privacy reviewer on referral and promotion |
| P1-50 | The hang needs offset gaps at the end of listing.events, which come from transactions or compaction; neither is set up. It is a one-off job run by hand. | Next edit of listing_replay.go, or compaction or transactions on listing.events |
| P2-AN-HARDEN | Umbrella entry. Its useful parts are separate points in the trust cluster: C-02 (KYC file), C-03 (upload size), C-14 (vector repair), S-38 (login throttling). Only G21 bulk insert and G28 GA4 trigger token and outage retry remain. | First environment open to the public, or measured slow bulk writes |
| P2-AN-LONG | File length and one request id across tiers harm nobody today. The unnamed codes B1-B6, C7, D1, D6 and Other-1 to 7 are dropped, because no file describes them. | Next feature change in ListingForm.tsx, agora_env.py or llm_fake/server.py; request id when a cross-tier bug needs it |
| S-09 | Since SDK v1 only permanent record errors park a row, the SDK README documents the requeue calls, and no environment reads the alert rules. | First shared environment, or the first parked row seen locally |
| S-13 | Normal redelivery replays publish and delete in order for one listing, so the feed ends correct. Only an old record republished by hand brings a listing back. | A partial replay or DLQ republish of listing.events into engagement, or a deleted listing seen in the follow feed |
| X-17 | Nothing runs on a cluster and local work comes first. The fact stays in the GitOps README and in the first-deploy checklist. | Next use of the kind cluster with the eval screens |

### Dropped

| Id | Reason |
|---|---|
| P1-27 | The report's pick is to keep today's behaviour, so nothing is left to do. |
| X-42 | The service refuses to start without the secret, the cluster job generates it, and the runbook and release document carry the rule. |
| P1-28 | The report says to drop it unless conversion matters, and there is no traffic to convert. |

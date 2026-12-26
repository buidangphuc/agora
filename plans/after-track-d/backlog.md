# Backlog: plan for every point

Status: FINAL, 2026-12-24. Merged: P2 change A (PR 161), P11 (PR 162), K6 and F1 (wave 4a, PR 167), V1 (PR 166) and V2 (with the test rework, PR 170); V3 is reduced to a scan of real pages. Open: every other package of section 2, and P2 change B in wave 10. This continues [plan.md](plan.md): waves 2 to 8 stay as they are, a few packages here are pulled into them, and the rest runs as waves 9 to 19. Details: [backlog-packages.md](backlog-packages.md). Rules, sizes and the definition of done are those of plan.md.

## 1. Owner decisions, 2026-12-24

| Topic | Decision | Package |
|---|---|---|
| Xu | Spent directly at checkout, 1 xu = 1 dong. The platform pays, the seller is paid in full. No cap per order | K8a to K8f |
| Who may spend xu | An account with one completed order that was paid at least partly with money | K8e |
| Daily check-in | 200 xu. A successful invite stays 10,000 xu | K8a |
| Xu and refunds | Xu go back as xu and money as money, in the proportion used. Xu that expired in the meantime come back once, for 30 days | K8b, K8d, K8f |
| Xu expiry | 12 months after earning, oldest first | K8a |
| Ad clicks | Only a signed-in buyer costs the seller money, once a day per campaign | K9 |
| Reviews | No editing. Sellers can reply, and the text is checked for contact details | P4 |
| Direct refund | The call stays, without a button. Such refunds count in the figures and the buyer is told | K4 |
| Online payment | Provider flow and refunds with a mock provider | K1, K2, K3 |

Smaller choices are under "Decisions" of each package. They follow the recommendation and were not asked one by one.

## 2. Packages to build

| Key | Package | Size | Value now | Wave | Covers |
|---|---|---|---|---|---|
| P2 | Live chat push through the gateway | M | medium | 2, 10 | S-08 |
| P11 | Remove the session-context evaluation from ranker training | S | low | 3 | C-19 |
| V1 | The gate runs Go tests with the race detector | S | high | before 4 | N-20 |
| K6 | Days are cut at midnight in Vietnam | M | high | 4 | N-04 |
| V2 | Property tests for money and stock | M | high | 5 | N-21 |
| C8 | One Vietnamese document with all questions for the DPO and legal | M | high | 7 | - |
| V3 | Accessibility scan of the real main pages | M | medium | 8 | N-22 |
| K1 | Checkout shows only the payment methods the payment service can serve | S | medium | 8 | X-35 |
| C1 | The staging gateway starts with its own secret and runs one canary | S | low | 9 | N-06 |
| C9 | A backup can be restored, and the restore is timed | M | medium | 9 | N-12 |
| F5 | An erased seller cannot create new shop data | S | low | 9 | P2-TL-CREATEAFTER |
| F6 | Privacy review of referral and new-user vouchers | M | medium | 9 | P1-41 |
| K2 | Online payment through a provider: redirect, signed callback, status check | L | medium | 9 | P2-Q29 |
| P10 | Repair missing listing tags after an AI outage | S | low | 9 | C-14 |
| P3 | An admin can show a hidden review again | L | medium | 9 | P1-13 |
| C2 | Only declared callers reach a service: network policies on in the cluster | M | medium | 10 | S-01 |
| F1 | Analytics jobs finish and catch up: GA4 import and listing replay | M | medium | 10 | N-02, N-08, P1-50 |
| F4 | The follow feed ignores listing events that are too old | S | low | 10 | S-13 |
| F7 | E2e uses the real Langfuse, and one Google stub | M | medium | 10 | N-09 |
| K11 | Sellers edit price and stock in the product table | M | medium | 10 | P2-Q35 |
| K13 | Share links: one row per link, owners can delete, unused ones end | S | low | 10 | S-54 |
| K3 | Refunds go back through the provider | M | medium | 10 | - |
| K9 | Ad clicks: only a signed-in buyer costs money, once a day | S | medium | 10 | C-15 |
| C3 | The admin address on the cluster is closed by default (the apps run there since `plans/context-deploy` A9 and A14) | L | medium | 11 | X-19, S-23 |
| F9 | Split the three longest files | M | low | 11 | P2-AN-LONG |
| K12 | Save vouchers, remove old platform vouchers, and a shop name from the start | M | medium | 11 | C-20, P1-47 |
| K4 | Direct refunds are announced and correct the sales figures | M | low | 11 | S-47 |
| P1 | One request id and one trace from the web apps to the AI service, and one search over all logs | L | medium | 11 | C-21, N-03, N-13 |
| C4 | On the cluster the gateway sees the buyer's address, not a pod's | S | medium | 12 | S-24 |
| F2 | Warehouse looks up a batch once, not once per event | S | low | 12 | P2-AN-HARDEN |
| V4 | Load test: data stays correct when buyers compete | L | high | after A5, by 12 | N-23 |
| K16 | Addresses use administrative units, not free text | L | high | next | N-25 |
| K17 | The rest of the closed value lists: KYC document type, reasons, wallet entries, voucher codes, plan limits | M | high | next | N-26 |
| K18 | Variant colour and size come from a list | L | high | next | N-27 |
| K19 | Login by phone number or email instead of a username | M | high | with wave 5 | N-28 |
| V5 | E2e runs on released images; a machine builds only the unit that is changed | L | high | after A5 | N-29 |
| V6 | Leftovers of the test rework | S | medium | next | N-30 |
| K20 | The assistant reads budgets and sizes correctly | S | low | 12 | N-31 |
| K10 | A flash sale can limit units per buyer | M | medium | 12 | P1-34 |
| K7 | Referral rewards: fraud check, admin review and notifications | L | medium | 12 | P1-42 |
| P4 | Seller replies and a check on review text | M | low | 12 | P1-13, Owner decision 6 |
| P5 | Magic Listing takes the price from comparable listings | M | medium | 12 | P2-Q15 |
| C5 | **Built by `plans/context-deploy` A12 and A13 (2026-12-26).** KYC documents and product images can be uploaded on the cluster | M | medium | 13 | X-18 |
| F3 | Parked outbox rows: an alert and a requeue command | M | medium | 13 | S-09 |
| K15 | Orders, payments, seller balances and stock are compared every day | L | high | 13 | N-11 |
| K8a | One xu account in promotion, with lots that expire after 12 months | L | high | 13 | P2-Q30 (first part), Owner decisions 2 and 4 |
| C6 | The labelling screens work on the cluster | M | low | 14 | X-17 |
| K8b | Xu are held in the checkout and given back when an order ends unpaid | L | high | 14 | P2-Q30 (spending, part 1), Owner decisions 1 and 3 (unpaid endings) |
| P9 | Trusted sign-up count and personalisation consent rate in the admin app | M | low | 14 | P1-31, P2-Q33 |
| C7 | The shopping assistant is proven on the cluster and ready for a real model | S | medium | 15 | N-10 |
| K8c | Orders of 0 dong complete, and the seller of an online order is paid in full | L | high | 15 | P2-Q30 (spending, part 2), Owner decision 1 |
| K8d | Refunds of online orders give back money as money and xu as xu | L | high | 16 | P2-Q30 (endings, online), Owner decision 3 |
| K8f | Cash on delivery: the seller gets the platform share, and a return gives the xu back | M | high | 17 | P2-Q30 (cash on delivery), Owner decisions 1 and 3 |
| K8e | Buyers use xu at checkout, and the admin sees who earns from them | L | high | 18 | P2-Q30 (screens and abuse), Owner decision 1 |
| F8 | E2e steps wait for a condition, not for a time | M | low | 19 | N-05 |

"Value now" is honest about a product without users: low means that the work is correct but nobody waits for it. Low packages can be cut, unless another package depends on them.

## 3. Order

### Pulled into the running plan

- **P2 change A** into wave 2. Checked again, still right. A real bug: the chat store sorts by created_at ASC with LIMIT (contexts/messaging/chat/internal/store/chat.go:265), and the buyer app asks only for the first page. From message 51 on, new messages never show. W1 is the last editor of the chat unit and buyer chat before it (wave 1), and no wave 2 package edits them. Write only delta specs, because D3 repairs the main specs in this wave.
- **P11** into wave 3. Checked again, still right. A small deletion that makes each training run cheaper. T4 (wave 1) and T7 (wave 2) are merged. M5 edits the feature store input and not recsys, so no wave 3 package touches the ranker. P3 then finds a smaller ranker contract.
- **K6** into wave 4. Checked again, still right. Sellers see wrong day totals. It needs T5 (wave 2) and M5 (wave 3) in the same queries. M6, T2, T6 and T8 do not edit the analytics queries, the forecast, the check-in or analyticsRange.ts. K8a later moves the check-in, so its day must be right first.
- **C8** into wave 7. Checked again, still right. Legal and the DPO need the longest time. All packages it waits for (T1, T2, T5, W5, M4, M8) are merged after wave 6. It edits only docs/legal and its own lines in BACKLOG.md. The xu decisions are final, so their questions go into the first version.
- **K1** into wave 8. New entry. It includes change C of K2 (method read from the order). M3 (wave 2), M7 (wave 6) and W8 (wave 7, gaps.md) are merged. D6 and D7 do not touch payment, payment.proto, gateway payment.go or the checkout screens. With K1 here, the payment chain and the policy.go chain each move up one wave, so K8a starts in wave 13 and the whole plan ends one wave earlier. Merge it before the full e2e run that closes wave 8.

- **V1 to V4** are the missing test types of `docs/asdlc/ASDLC-v2.md` section 7a. The owner approved their scope and order on 2026-12-24. V1 is built (PR 166). V2 is built ahead of its wave, with the rework of the test suite. The component tests of the three apps run axe since then, so V3 keeps only the scan of real pages. V3 goes into wave 8, where no other package except K1 edits a screen. V4 waits for package A5 of the deploy platform plan (`plans/context-deploy`, not merged yet), whose stop gives the measured memory. It should be done by wave 12, before the xu chain. The fifth missing type, smoke, is not a package here: one shared set is part of A4 of that plan.

### New waves

**Wave 9 - provider payment flow, review unhide, erasure marks, restore drill, small repairs**: K2, P3, F5, F6, P10, C1, C9. K1 moves to wave 8, so K2 (changes A and B) starts here. K2 is alone in payment, gateway server.go, the checkout pay pages and compose. P3 is alone in engagement, analytics, feature store, recsys, policy.go and the admin reviews page. F5 is alone in listing and F6 in referral and promotion; agree the form of the erasure mark (F5) before F6 writes its fixes. P10 is alone in search. C1 follows D7 and is alone in the Vault script and the staging gateway values. C9 follows D7, is alone in the backup manifests and runs its drill on the kind cluster after the proof of C1.

**Wave 10 - refunds through the provider, ad clicks, live chat, share links, bulk edit**: K3, K9, K11, K13, P2 change B, F1, F4, F7, C2. K3 follows K2 at once, so unmatched money waits as short as possible; it is alone in payment, policy.go, audit.proto and the admin payout screen. K9 follows F6 in promotion, K13 follows F6 in referral, K11 follows F5 in listing. P2 change B waits for K2, because both edit the gateway start-up and stream code; it is alone in chat, units.yaml, CONTEXT_MAP.md and redpanda.yaml. F1 follows P3 in analytics and F4 follows P3 in engagement. F7 is alone in llm_fake and the AI and GA4 steps. C2 follows C1 and is alone in the chart and the local values. This wave is wide but most packages are S; build them in parallel and run the heavy suites one at a time.

**Wave 11 - direct refunds in the figures, saved vouchers, one trace, file splits, web apps on the cluster**: K4, K12, P1, F9, C3. K4 follows K3 in payment and F1 in analytics, and is alone in order, notification and CONTEXT_MAP.md. K12 follows K9 in promotion and has policy.go and audit.proto after K3. P1 follows P2 change B in the gateway start-up code and K2 in compose, and is alone in web session and ai. F9 follows F7 in llm_fake and K11 in the seller app; merge its agora_env.py PR while no feature env runs. C3 follows C2 in the chart, the local values and the gateway values.

**Wave 12 - referral review, buyer limit, seller replies, price help**: K7, K10, P4, P5, F2, C4. K7 and K10 are the last packages that the xu chain waits for. K7 follows K13 in referral, K4 in notification and CONTEXT_MAP.md, P1 in compose and K12 in policy.go and audit.proto. K10 follows K12 in promotion and K4 in order. P4 is small now: engagement, the buyer review feature and one seller page; it must land before K8a, which removes calls from the same contract and unit. P5 follows P1 in ai and F9 in the listing form. F2 follows K4 in analytics. C4 follows C3 in the chart and the web and gateway values.

**Wave 13 - one xu account, outbox alert, daily comparison, cluster storage**: K8a, F3, K15, C5. K8a needs K6, F6, K7 and K12, all merged now. It is alone in promotion, engagement, buf.yaml, policy.go, units.yaml, CONTEXT_MAP.md and the buyer account pages. F3 has compose, the Go SDK and the staging values to itself. K15 is alone in payment, order and listing code and adds its alert rules after F3 is merged. C5 follows C3 and C4 in the cluster Makefile and edits only storage, verification and listing manifests.

**Wave 14 - xu held in the checkout, account numbers, labelling on the cluster**: K8b, P9, C6. K8b needs K8a, K10 and K4 and is alone in promotion, order, order.proto and buf.yaml. The owner's answer on expired xu is needed before it starts. P9 is alone in identity, policy.go and the admin insights page, one wave after K8a. C6 has units.yaml, CONTEXT_MAP.md, AGENTS.md, the Vault script and the local values to itself.

**Wave 15 - orders of 0 dong, assistant on the cluster**: K8c, C7. K8c needs K8b, K2 and K3 and is alone in payment, order, the notification order texts and the seller order views. C7 touches only GitOps tests, one e2e tag, a runbook and the ai README. It is not beside C5 or C6, because all three change the deploy-runtime spec and use the one kind cluster.

**Wave 16 - refunds return money and xu**: K8d. It changes the refund arithmetic for every order in payment, order and promotion, and edits topics.txt, redpanda.yaml, units.yaml and CONTEXT_MAP.md. Nothing else is left that could run beside it.

**Wave 17 - cash on delivery share**: K8f. It needs the split function, the ledger types and ReturnXu of K8d, and edits the same units: payment, order, promotion and notification.

**Wave 18 - xu at checkout**: K8e. No buyer may spend xu before every ending works, so the screens come after K8f. The owner's answer on new accounts is needed before it starts.

**Wave 19 - e2e waits and final check**: F8. F8 edits step files of almost every group, so it runs alone and last. Close with one full e2e run on clean volumes, reread the check table of C8, empty the finished lines from BACKLOG.md and delete the folder of this plan.

### Rules between packages

- D5 (wave 7) against K7 and K8a: D5 deletes ReferralRewardReleased because it has no consumer. Both later packages consume it. D5 must keep it.
- The xu chain K8a, K8b, K8c, K8d, K8f, K8e runs strictly one per wave, 13 to 18. All six edit promotion, order or payment and their contracts. Nothing can shorten it except joining packages, which would make them too large to review.
- Why the chain cannot start before wave 13: promotion has four editors first (F6, K9, K12, K10), one per wave from 9 to 12, and policy.go has P3, K3, K12 and K7 in the same four waves.
- K1 in wave 8 is what makes wave 13 possible. If K1 slips to wave 9, then K2, K3, K4, K12, K7 and the whole chain each move back one wave and F8 ends in wave 20.
- payment and payment.proto, one editor per wave: K1 (8), K2 (9), K3 (10), K4 (11), K15 (13, not the proto), K8c (15), K8d (16), K8f (17), K8e (18).
- Order service and order.proto: K4 (11), K10 (12), K15 (13), K8b (14), K8c (15), K8d (16), K8f (17), K8e (18). Each takes the next migration number after the merge before it.
- K15 against the xu chain: K8c, K8d and K8f change what an order, a refund and a cash-on-delivery sale are worth. Each updates the rules of K15 in its own change, and its e2e run must end without an open item.
- K15 against F3 (wave 13): merge F3 first. K15 needs its metrics export, its alert file and its requeue command.
- Promotion: F6 (9), K9 (10), K12 (11), K10 (12), K8a (13), K8b (14), K8d (16), K8f (17), K8e (18). Referral: F6 (9), K13 (10), K7 (12), K8c only a test (15). Notification: K4 (11), K7 (12), K8c (15), K8d (16), K8f (17).
- Engagement: P3 (9), F4 (10), P4 (12), K8a (13). Analytics: P3 (9), F1 (10), K4 (11), F2 (12), K8c only a test (15).
- adminProcedures in edge/gateway/internal/edge/policy.go has a pinned test. Its editors P3 (9), K3 (10), K12 (11), K7 (12), K8a (13) and P9 (14) are in six different waves.
- K3, K12 and K7 each raise the pinned number of audit actions, in waves 10, 11 and 12; each takes the current number plus one.
- infra/compose/services.yaml: K2 (9), P1 (11), K7 (12), F3 (13), K8e (18). P3, P10 and K8a leave it alone.
- units.yaml and CONTEXT_MAP.md: P2 change B (10), K4 (11), K7 (12), K8a (13), C6 (14), K8d (16). topics.txt or redpanda.yaml: P2 change B (10), K7 (12), K8d (16).
- buf.yaml: D6 removes the last exception in wave 8, K8a adds one for the check-in and loyalty calls in wave 13, K8b removes it in wave 14. K4 needs none, because the refund call stays.
- Gateway start-up and server code: K2 (9), P2 change B (10), P1 (11). In every wave the other packages edit only their own forwarder file.
- Gateway and web values in GitOps: C1 (9), C2 (10), C3 (11), C4 (12). The cluster Makefile: C9 (9), C2, C3, C4, C5 (13), C6 (14). Cluster packages share one kind cluster, so only one runs its proof at a time.
- C2 makes the caller lists exact, so a later call without its policy entry turns the test red. This concerns K7 (referral to audit) and C6 (gateway and ai to eval).
- F7 (10) then F9 (11) edit e2e/fakes/llm_fake. F9 (11) comes before P5 (12) in the seller listing form.
- V2 against later packages: a package that changes a money or stock rule updates its property (`git grep -l pgregory.net/rapid`) in the same PR. K8b to K8f change most of them.
- V3 against K1 (wave 8): K1 edits the checkout screens. V3 scans them after K1 is merged, in the integration branch.
- V4 against K15 (wave 13): V4 has its own checks through the API. When K15 exists, the load test runs the K15 comparison instead of repeating its rules.
- V3 and V4 each delete their row under "Not in place yet" in ASDLC-v2.md section 7a and in the same PR change the phase table if needed. V1 and V2 have done so.
- K6 against P9: K6 cuts weeks at Monday in Vietnam, while the P9 design says Monday in UTC. P9 must follow K6.
- F6 against its own decision 'one review after the last planned change': nine later packages change referral or promotion. The review still comes first, because K7 and K8a extend the handlers with the suspected defect; each later package gets its own privacy review.
- K9, K11 (wave 10) both work in apps/seller/src/features/seller, but in different files (AdCampaignTable against ProductTable and ProductList). Merge K9 first.
- K10 and P4 (wave 12) both change what the buyer product page shows; K10 edits the price and quantity part, P4 only the review feature.
- C8 against F5, F6 and K9: they add questions to the DPO table in BACKLOG.md, which C8 replaces by one document.
- Two owner answers are open and have a date: what happens to xu that expired before a cancel or return (before K8b, wave 14), and whether a new account may spend xu before it has paid with money (before K8e, wave 18). The plan has a default for both.
- Feature entries, unit READMEs, e2e feature files, GitOps tests, floor.yaml and BACKLOG.md stay shared additive files, as in the running plan: merge by entry, and only the integrator updates the floor once per wave.

### Changes to packages of plan.md

- **D4**: In step 6 also upload the picture in listing_with_picture of the chat inbox scenario, send size_bytes and delete the faked route (the part taken from F7).
- **D5**: In change 2 remove only UserRoleGranted. Keep ReferralRewardReleased, its sweeper code, its exactly-once test and its specs, because K7 and K8a consume it. The row in CONTEXT_MAP.md stays 'no consumer yet' until K7.
- **D7**: Drop the checklist line that the Vault job overwrites the GA4 keys; the job already keeps them. When C1 to C6 land, each removes its own line from the checklist.
- **W8**: In step 5 also hand the owner the comment line of X-41 in the buyer example environment file, because a hook blocks agents there.
- **M7**: No change to its steps, but it removes the promotion outbox. The xu chain needs none: K8d adds only a consumer to promotion.
- **M1**: No change to its rule. K8d raises the return cap to money plus xu. K8f gives cash-on-delivery returns with xu or a platform voucher a 3-day deadline for the platform part only, after which the seller can no longer reject that return.
- **M2**: No change to its own steps. Its ban pass leaves the xu release to the sweep of K8b, as it does for flash holds; paid orders return xu through the refund of K8d. Its rule 'stop calling promotion after the first failure in a tick' also covers the xu release.
- **M3**: K8f adds the cash-on-delivery share to the payout hold. K8e adds two numbers and a mark to the rows of ListPayouts.
- **M5**: No change in its formulas, but refund_amount, goods_amount and cumulative_refunded_amount mean order value, money plus xu. K8d adds xu to goods_amount.
- **M8**: K8f extends its text that Agora cannot replace the money of a cash-on-delivery order, for orders with xu. The dispute and the 7-day limit then concern only the cash part. K8f uses its column status_changed_at for the 3 days.

## 4. Not built now

The design is kept in backlog-packages.md. The points stay in `BACKLOG.md`.

| Key | Package | Waits for |
|---|---|---|
| K5 | Daily comparison with the payment provider | The real adapter needs: a sandbox account that only the owner can open (business papers for live use), its keys in the secret index, a public HTTPS address for the callback, and a legal check of refund terms. With the sandbox keys it is one more M package. |
| P6 | Magic Listing reads the product photo through a model that accepts images | A model that reads images, reachable through the ai unit, with a budget; about 30 real product photos with the right category to judge the answers; and the DPO's answer on sending photos to that provider. |
| P7 | Email reminders: consent, unsubscribe and the abandoned cart | Real delivery needs a mail provider account, a sending domain with SPF, DKIM and DMARC records, the one-click unsubscribe header that mail providers ask for, and the approved consent text. Until then only the mock sender runs. |
| P8 | Flash-sale reminder | Real email waits for the same items as P7. |
| P12 | Search ranking: training data and an offline check, no learned model yet | Real buyers who search and allow personalisation, at least 1,000 searches with a click over 14 days. Then: log the scores of each hit, train the ranker on them, serve it behind the existing experiment arms and compare it with real traffic. A real embedding model should come first, because the local one is a stand-in. |
| P13 | Mobile trial: login, session refresh and one listing page | A real app needs the owner's go decision, developer accounts for the stores, real devices, and a plan for push notifications. |
| P14 | Check-in reminder | Xu at checkout (K8e) and the same items as P7. |
| K14 | Automatic identity check behind a provider port, with a mock provider | A vendor contract and test account, the DPO's agreement to send identity documents to a third party with a consent text for sellers, and the vendor's face check, which needs its own capture screen. |

Parts of built packages that also wait:

- P11: A later version needs real sessions with campaigns, a fixed campaign vocabulary stored with the model, and a request field that carries the campaign to the serving ranker.
- K6: The GA4 comparison day needs a real GA4 property with a known time zone.
- C8: The answers of legal and the DPO. They also supply the seven legal texts, the operator details, the KYC consent wording and the list of prohibited goods, which nobody here can write.
- F6: The legal basis and the retention of invitation records need the DPO's and legal answers to P1-09.5, P2-TL-LAW.4 and P2-TL-LAW.5.
- C9: Volumes for Postgres and MinIO, a backup bucket outside the cluster, a backup of the uploaded files and their key, and point-in-time recovery. All need a real environment.
- C2: Service identity (mTLS) and broker authentication with topic ACLs. Both are needed before untrusted workloads share a cluster. They need a real shared cluster, a certificate issuer and a broker with authentication. Run netpol-check again there, because its network plugin may differ from kind.
- F7: Proof against the real Google needs a GA4 property, its API secret and measurement id, a published GTM container, and the DPO's answer to P1-09.3. Then send one purchase to Google's validation endpoint by hand and record the result in the first-deploy checklist (D7).
- K9: Real invoicing of ad spend (wallet type AD_SPEND is reserved in payment.proto) is not in this point and needs a pricing decision.
- C3: The real office or VPN address range from operations (S-23), a DNS name and a real certificate for each host, and an ingress that sees the true client address. The range then goes into ingressAllow.admin of that environment's file. The images must be built again with that environment's hosts.
- K12: Ingress and Argo for the admin app, the other half of the old P1-47, stay under X-19.
- C4: A real environment with a load balancer in front of the ingress. Its address or PROXY protocol setting must be configured in the controller, and TRUSTED_PROXY_HOPS of the web apps checked. Run the check script there.
- F2: Tuning BATCH_MAX_SIZE and the flush interval needs real event volume.
- K7: Signals from a shared IP address, device, phone or delivery address need the DPO's answer first, because referral would receive new personal data. They would come as a yes/no answer from identity or order, never as raw values.
- C5: A real environment: persistent storage, a KMS key from Vault or a cloud KMS with a backup, and storage users for each service instead of the root user. The code already refuses minioadmin in staging and prod (contexts/identity/verification/internal/config/config.go, listing config.go). Real documents also wait for the DPO answer on retention.
- F3: Delivery to a person needs a shared environment and a real receiver (mail or chat) in Alertmanager. Today the only route is the webhook-logger.
- C6: Labelling real conversations needs a real language model (C7), real buyers and the DPO answer P1-09.8. A real environment also needs its own Langfuse, or eval stays without tasks there.
- C7: Real language: a provider account and key, which the owner puts into Vault himself, a budget limit, and the DPO answer P1-09.8, because conversations would leave the system.
- K8e: Before real buyers: a legal text for the xu programme and the tax treatment of platform-paid discounts. Real money must not flow before K8f is merged.

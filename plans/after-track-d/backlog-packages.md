# Backlog work packages

Details for [backlog.md](backlog.md). When texts differ, the owner decisions win, then "Final corrections", then "Corrections", then the steps. Paths are from the code on 2026-12-24; check them before you start.

## P2. Live chat push through the gateway

Wave 2, 10, size M, value medium. Covers S-08.

**Goal.** A new chat message appears in an open conversation without waiting for the 4-second poll, in a thread of any length and on any number of gateway replicas.

**Corrections**

- Move change A to wave 2 as its own PR. Change B in wave 9 then depends on it.

**Final corrections**

- Change A is its own PR in wave 2. Change B runs in wave 10 after K2, because both edit the gateway server code.

**Steps**

1. Change A chat-latest-page, a bug fix that merges alone and first. GetThreadMessages returns the OLDEST page: ORDER BY created_at ASC LIMIT (contexts/messaging/chat/internal/store/chat.go:264-265), and the buyer app asks for the first page with the default size 50 (apps/buyer/src/lib/gateway/chat.ts:115-120). From message 51 on, new messages never show, with polling or with push. Page 1 becomes the newest messages, returned oldest first; the cursor walks back in time; order by created_at and id -> verify: red Postgres test with 60 messages: page 1 holds number 60; pages have no gap or repeat with equal timestamps
2. Change A, buyer: a 'Xem tin nhắn cũ hơn' control loads the next page, and a refresh merges by message id so loaded older messages stay -> verify: vitest
3. Change B chat-live-push: deltas for edge-stream-and-http-policy, chat-service and gateway-service-runtime -> verify: openspec validate --strict
4. edge/gateway: new package internal/chatfeed with a Kafka consumer without a consumer group, as internal/revocation/consumer.go does, so every replica reads every partition. Pass an end-of-topic start offset, because NewConsumerClient starts at the beginning when the group is empty (packages/go/pkg/kafkax/kafkax.go:181-182) -> verify: Go test with a real broker: two consumer and broker pairs both deliver one message; an old message is not replayed at start
5. For platform.chat.v1.ChatMessage only, call Broadcast('chat:'+thread_id, 'chat.message', {message_id}). Send no text, sender or recipient. Skip undecodable records and count them -> verify: test on the exact payload keys; a bad record does not stop the feed; logs contain no user id and no thread text
6. app/run.go: run the feed as a lifecycle component. Kafka being down must not block start or readiness. Add up and lag gauges like revocation/metrics.go -> verify: run_test with the broker down: the gateway is ready and rooms still open
7. apps/buyer: new hook in features/chat that opens one EventSource with credentials to NEXT_PUBLIC_GATEWAY_URL/api/events/live?room=chat:<id> for the open thread. On open and on each hint, call fetchThreadMessagesAction. Join hints that arrive during a running fetch into one more fetch -> verify: vitest with a fake EventSource: one hint gives one fetch; ten hints during a fetch give one more
8. Failure path: a browser EventSource cannot read the HTTP status, so 401, 403, 429 and 503 look the same (closed). On a closed stream or the named 'unauthenticated' event, run the fetch action first, because its request passes the session middleware and renews the cookie, then reconnect with a growing wait and stop after 5 failures in a row until the thread or tab changes. Close the stream when the tab is hidden and reopen it when shown -> verify: vitest for the named event, a closed stream, five failures, hidden and shown
9. Chat.tsx:171: keep polling as the fallback: 30 s while the stream is open, 4 s while it is not -> verify: vitest with fake timers
10. Replacing the message list must not drop an unsent temporary message -> verify: vitest: a hint during a send keeps the temporary message until the server copy arrives
11. Update CONTEXT_MAP.md (chat.events is read by notification and gateway), units.yaml, the known gaps in the gateway and chat READMEs, the room comment in realtime.go and the topic comment in redpanda.yaml -> verify: units.py --check, repo_doctor

**Proof.** Red first: the 60-message test, and a Go test that publishes one chat.events record and expects an event in the room; nothing arrives today. End to end: a buyer and a seller have the same thread open; the seller's message shows in the buyer's browser within 3 s with the fallback poll held at 30 s. Repeat with two gateway containers, one browser on each. A stranger still gets 403.

**Depends on.** D6

**Touches.** contexts/messaging/chat/internal/store, edge/gateway/internal/{app,config,edge}, edge/gateway/internal/chatfeed (new), apps/buyer/src/features/chat, apps/buyer/src/lib/gateway/chat.ts, docs/architecture/CONTEXT_MAP.md, units.yaml, contexts/messaging/chat/README.md, infra/gitops/platform/infra/redpanda.yaml, e2e/tests/e2e/features/chat, openspec/specs

**Risks.** The message goes through the chat outbox first, so delivery takes about 1 to 2 seconds. The browser must send the session cookie to the gateway host: this works on localhost, but a deployed setup needs both on the same site and the cookie name 'session' (edge/collector.go:423). Browsers allow few parallel connections per host over HTTP/1.1, so open only one stream per tab. Messages sent while a replica's feed is down are found by the 30 s poll.

**Decisions**

- Fix the oldest-page bug inside this package. Without it, live push would show nothing in a longer thread. It can be moved forward, because it is a small separate change.
- Push a hint, not the message. The message is read through the normal call, so there is one path for access checks, order and format, and a lost hint costs only delay.
- Reuse the room check on main (realtime.go authorizeThread) without change. It runs once at open; the participants of a thread never change and watchStream ends the stream on expiry or revocation.
- No Redis or shared broker. Every replica reads the topic, which is enough at this size.
- The thread list and an unread badge in the header are not included.

**Waits for.** Nothing for local use. A deployed environment needs a shared site for the buyer app and the gateway, and an ingress that does not buffer event streams.

## P11. Remove the session-context evaluation from ranker training

Wave 3, size S, value low. Covers C-19.

**Goal.** A training run no longer trains a second model whose result nobody can use. The campaign columns stay in the export for later.

**Corrections**

- Run it in wave 3, after T7 has changed the recommendations spec.

**Final corrections**

- Run it in wave 3, after T7 has changed the recommendations spec.

**Steps**

1. OpenSpec change drop-ranker-context-evaluation: remove the requirement 'Session acquisition context is an evaluated ranker training feature' from recommendations and keep the export requirement with its seven columns -> verify: openspec validate --strict and spec_sync --strict
2. recsys/ranker/stage.py: delete _context_matrix, evaluate_variant, _evaluate_context, the call at line 254 and the context argument of _summary; training.py: delete CONTEXT_COLUMNS and the extras in read_dataset -> verify: a red test that counts model fits in one promotable run: 3 today, 2 after
3. Delete tests/test_ranker_context.py, its FEATURES entries and the context part of the e2e steps, but keep the e2e check that the export has the columns -> verify: recsys suite, features --strict, grep context_features is empty outside history
4. Write the reason and the real requirements for a later version in the recsys README -> verify: docs-sync

**Proof.** The run report has no context fields, the published model and its metrics are the same as before for one fixed dataset, and the run makes one training fit less.

**Depends on.** T4

**Touches.** contexts/ai/recsys, openspec/specs/recommendations, e2e/tests/e2e/step_definitions/recsys_consent_context_steps.py

**Risks.** Low. Check that no dashboard or registry entry reads context_features before deleting it.

**Decisions**

- Delete it instead of making the serving ranker accept it. The dataset rank_training@v2 has no session columns, so the comparison never runs on real data; every run only trains the baseline variant once more.
- The code could not be served as it is: it numbers the campaigns new in each run (stage.py:115-121), so the same number means another campaign at serving time.

**Waits for.** A later version needs real sessions with campaigns, a fixed campaign vocabulary stored with the model, and a request field that carries the campaign to the serving ranker.

## V1. The gate runs Go tests with the race detector

Before wave 4, size S, value high. Covers N-20.

**Built** in PR 166: the `go` job and `red_first.sh` run with `-race`, a package may take 20 minutes, and latency limits do not count under the detector.

**Goal.** A data race inside a Go service turns the gate red. Before the package, `make test UNIT=<unit>` had `-race`, but the job `go` of tools/asdlc/ci_local.sh ran `go test -p 2 ./...` without it.

**Steps**

1. Run every Go unit and packages/go once with `-race`, through the build lock. Record the races found, and the time and peak memory next to a run without the flag -> verify: a table in the PR
2. Fix each race in its own commit, with the test that shows it. A race that needs a larger change goes to the owner before the gate changes -> verify: the unit is green with `-race -count=3`
3. Red test in tools/asdlc/tests/test_ci_local_units.py: the command of the Go job has `-race`. Then add the flag to check_go -> verify: red, then green
4. If the time or memory of step 1 is too much for this machine, lower `-p` before anything else. Leaving units out needs the owner's yes -> verify: `UNITS=all ci_local.sh go` ends green
5. docs/asdlc/ci.md, docs/agents/project.md, and the row in ASDLC-v2.md section 7a -> verify: the job `repo`

**Proof.** A planted race in a scratch branch passes the gate today and fails it after the change.

**Depends on.** The PR of `docs/wave-process` (section 7a)

**Touches.** tools/asdlc/ci_local.sh, tools/asdlc/tests, docs/asdlc, docs/agents/project.md, and Go units only where step 1 finds a race

**Risks.** The gate gets slower. The detector sees only races that a test runs into, and it says nothing about overselling between two transactions; V2 and V4 do that.

**Decisions**

- The flag goes into the existing job, not into a second one. Reason: two runs of the same suite cost more than one slower run.

## K6. Days are cut at midnight in Vietnam

Wave 4, size M, value high. Covers N-04.

**Goal.** Revenue, forecast, cohort weeks and the daily check-in use the Vietnam day, not the UTC day that starts at 07:00.

**Corrections**

- It runs in wave 4, before K8. It owns the Vietnam day of the check-in. Put the Vietnam Monday helper where P9 can state the same rule.

**Final corrections**

- Runs in wave 4. It owns the Vietnam day of the check-in and the Vietnam Monday helper, which K8a and P9 reuse.

**Steps**

1. OpenSpec change vietnam-business-day: a new short requirement that a business day is Asia/Ho_Chi_Minh and stored times stay UTC; deltas on order-facts, demand-forecast-job, analytics-experiment-reports and seller-analytics-access -> verify: validate --strict
2. analytics internal/query: one helper that renders the day expression, column + INTERVAL 7 HOUR. Use it in RevenueBreakdown (duckdb.go:80). Comment in analytics.proto that DayRevenue.day is a Vietnam date -> verify: red test, sales at 16:59Z and 17:00Z fall on two days; the memory repository (querytest/memory.go:100) agrees
3. Cohorts: utcMonday exists twice (query/reports.go:16 and rpc/reports.go:34) and a window is snapped in both. Keep one Vietnam Monday helper and snap only in the query. sday, cw, the act dates, the weekly query, the 'day has ended' limits in dn and the loop that stops at now (reports.go:140-147) all use the same shifted time. The 30-day repeat rule compares moments and stays -> verify: red cohort test with a sign-up on Sunday 18:00Z that belongs to Monday; a second test that the current week is not counted early or late
4. apps/seller domain/analyticsRange.ts: rangeWindow starts at Vietnam midnight of the first day, and daysInRange compares date strings instead of Date.parse, which reads the day as UTC midnight -> verify: vitest at 06:30 and 23:30 Vietnam time shows exactly 7 days and full first-day revenue
5. forecast: as_of.date() is used in three places (extract.py:96-97, selection.py:45 and through it the published start date), so turn as_of into Vietnam time once, in _parse_as_of (cli.py:18). read_paid_series groups and filters by the Vietnam date (extract.py:114-118), and so does extract_daily_sales_dataframe (extract.py:28). The schedule stays -> verify: red pytest, a sale at 18:00Z counts for the next day, and the first forecast day is the day after the last complete Vietnam day
6. engagement check-in: rpc/loyalty.go passes UTC time and CheckIn (store/loyalty_pg.go:15) cuts it in UTC, so a buyer can check in twice in one Vietnam morning, before and after 07:00. Compute the Vietnam date once in the handler and store that date -> verify: red test, 23:30Z and 00:30Z are one day; 16:59Z and 17:00Z are two; the streak continues
7. Write down what stays UTC, with the reason: technical daily charts and judge agreement of the eval service, training snapshots, the GA4 import day and the GA4 comparison (ga4import/importer.go:105, ga4_reconcile.go:41), because a GA4 export day follows the time zone of the GA4 property, which is not known yet. The referral daily cap already uses Vietnam time -> verify: one table in the analytics README, checked by a grep list in the PR

**Proof.** Red first: the RevenueBreakdown test above. End to end: the seller's revenue table shows an order under today's Vietnam date; because the clock cannot be moved in e2e, the boundary itself is proven in the store tests.

**Depends on.** T5; M5 (both edit the same queries and read_paid_series)

**Touches.** contexts/analytics/analytics/internal/{query,rpc}, contexts/analytics/forecast/forecast/{extract.py,cli.py}, contexts/community/engagement/internal/{rpc,store}, contracts/platform/analytics/v1 (comments), apps/seller/src/features/seller/domain/analyticsRange.ts, openspec

**Risks.** Old figures move between neighbouring days once. An open streak can jump on the day of the change; there is no real data. The forecast series shifts, so its backtest numbers change a little.

**Decisions**

- A fixed +7 hours in SQL: Vietnam has no summer time, and the DuckDB time zone extension is not needed.
- GA4 stays as it is until a real property exists; its time zone must then be read from the property (note for N-08).
- No setting for the time zone: the marketplace is VND and Vietnam only.

**Waits for.** The GA4 comparison day needs a real GA4 property with a known time zone.

## V2. Property tests for money and stock

Wave 5, size M, value high. Covers N-21.

**Built** ahead of its wave, with the rework of the test suite: `rapid` properties in order, payment, promotion and listing as listed below, and also in referral, engagement, identity, verification, search, chat, notification, eval and the gateway. The row in section 7a is gone.

**Goal.** The rules that must always hold for money and stock are tested with generated input, not only with chosen examples. ASDLC-v2.md section 7 asks for this, and before the package no such test existed.

**Steps**

1. Read the rules in the current code and specs and list them in the design, one line each, with the function that carries them. Start from the list in step 3 -> verify: every rule names a spec scenario or gets one
2. Add `pgregory.net/rapid` as a test dependency of the root module and write the first property -> verify: a planted off-by-one is found and shrunk to a small example
3. Pure rules, one test file per unit:
   - order, allocateBundleDiscount (bundle.go): the shares add up to the discount, and no share is negative or above its price
   - promotion, computeDiscount (voucher_reserve.go): between 0 and the subtotal, and never above the cap of the voucher
   - payment, CommissionEntry (commission.go) and the reversal in refund.go: any sequence of partial refunds reverses at most the commission, and exactly the commission after a full refund
   -> verify: each property fails when its rule is broken by hand
4. Rules over a sequence of calls, on a real Postgres with a small number of steps: listing (reserve, commit, release, stock change) never has negative stock, and free plus held plus sold stays equal to what was put in; payment (settle, refund, payout, reject) keeps the balance equal to the sum of the ledger -> verify: as in step 3
5. The kind `invariant` and `tests.property` for these entries in FEATURES.yaml; remove the row in section 7a -> verify: `make -C e2e features-check`

**Proof.** For each property the PR names the hand-made mistake that turned it red. A real defect found on the way is fixed with its own test, or goes to the owner when it changes behaviour.

**Depends on.** nothing; merge after W4 (promotion) in this wave

**Touches.** go.mod, go.sum, new test files in contexts/ordering/order, contexts/payment/payment, contexts/growth/promotion, contexts/catalog/listing, their FEATURES.yaml, docs/asdlc/ASDLC-v2.md

**Risks.** A property that repeats the formula of the code proves nothing; it must state a rule. Generated tests on Postgres are slow, so the number of cases stays low in the gate. A failure must print its seed.

**Decisions**

- `rapid`, not `testing/quick`. Reason: it shrinks a failing input and can test sequences of calls. It is a new test dependency and is not part of any image.
- Go only. Prices in the web apps are display; the services decide.

## C8. One Vietnamese document with all questions for the DPO and legal

Wave 7, size M, value high. Covers no single point.

**Goal.** The section 'Questions for the DPO and legal' of BACKLOG.md becomes one document in Vietnamese that the owner can send as it is. It covers all its rows: P1-07 with P2-TL-LEGALTEXT and S-67, P1-15, P2-TL-LAW.1 to LAW.8, P2-TL-IMAGES, P1-10, X-46, and P1-09.1 to P1-09.13. For each question it says in plain words what the system does today, checked in code, which choices exist, what each choice changes, and what we do until there is an answer.

**Corrections**

- Run it in wave 7. It becomes the only list of questions for the DPO and legal; later packages add rows there. Reread the check table in wave 18 and on the day of sending.

**Final corrections**

- Run it in wave 7. It becomes the only list of questions for the DPO and legal; later packages add rows there. Add from the start: a text for the xu programme, expiry after 12 months, loss of xu at account deletion, how long the xu history is kept, the tax treatment of discounts paid by the platform, and shared address or device as a fraud signal. Reread the check table in wave 19 and on the day of sending.

**Steps**

1. Write docs/legal/cau-hoi-dpo-phap-che.check.md, an internal English table: question number, backlog id, claim, code path and line, test name, true or not. Read the code, not the specs. Checked already for this plan: cancel window 48 h, sessions 30 days and login history 180 days (contexts/identity/identity/internal/config/config.go), listing reports 730 days (contexts/community/engagement/internal/config/config.go), rejected KYC 90 days (contexts/identity/verification/internal/app/app.go), voucher holds 30 days (contexts/growth/promotion/internal/app/app.go), prohibited list with 7 entries (contexts/catalog/listing/internal/screen/terms.txt) -> verify: every claim has an opened path:line
2. For each claim about deletion, export and refused consent, name the unit or e2e test that proves it. Where none exists, run that one case on a feature env with a short cancel window and a test user -> verify: the result matches the text, or the text and the BACKLOG row are corrected
3. Complete the cookie question. The backlog row names four cookies. The code also sets seller_session and seller_refresh (30 days), admin_session and admin_refresh (8 hours) (packages/web/session/src/config.ts), a password-change flag for admins, the consent cookie agora_consent, and agora_welcome_dismissed and agora_checklist_dismissed for 14 days (apps/buyer/src/features/welcome/actions.ts) -> verify: a grep over all cookie writes gives the same list, with name, purpose, lifetime and who sets it
4. Add browser storage to the same question. The tracking code writes a lasting visitor id bds_anonymous_id to localStorage and bds_session_id to sessionStorage, and the function has no consent check (packages/web/analytics/src/dispatcher.ts). Check what the gateway keeps of these ids for a visitor who refused, and state it also under P2-TL-LAW.2 -> verify: one browser run with consent refused shows the stored keys and the stored event
5. Write docs/legal/cau-hoi-dpo-phap-che.md in Vietnamese. Part 1: one page on what Agora is, that it has no real users yet, and which answers block a launch. Part 2: questions for legal. Part 3: questions for the DPO, grouped as consent and tracking, deletion, retention, KYC, sending data abroad, staff access. Part 4: tables of data kinds, retention periods, and cookies with browser storage. Each question has a number, today's behaviour, the choices with our proposal, and an empty answer field. Say openly that legal statements in our notes, such as the 72 hours, were never checked -> verify: no code path, internal id or unexplained English term in it
6. A script compares the ids of the check table with BACKLOG.md before the section is shortened -> verify: none is missing and none appears twice
7. A cold reader who does not know the code reads the document and lists every unclear sentence -> verify: the list is empty after one more round
8. Export it to .docx for sending and give the file to the owner. Do not commit the export -> verify: the file opens with its tables intact
9. Shorten the BACKLOG section to one line for each group that links to the document and names what follows the answer -> verify: docs-sync

**Proof.** Every row of the backlog section appears once in the check table with an opened path and a test or a recorded run. The owner can send the file without adding anything except the recipient.

**Depends on.** T1 and T2 (account email); T5 (13 months, error topics, consent parser); W5 (hidden reviews); M4 and M8 (deletion rules, COD claims)

**Touches.** docs/legal/cau-hoi-dpo-phap-che.md, docs/legal/cau-hoi-dpo-phap-che.check.md, BACKLOG.md

**Risks.** A wrong statement of today's behaviour is worse than none, because the answer would be built on it. The text asks questions and must not sound like legal advice. New retention rules in other packages of this backlog plan can make a line old: go through the check table again on the day of sending.

**Decisions**

- One document with two parts and not two documents. Reason: many answers of the DPO depend on the law that legal names.
- Vietnamese main text, although project docs are English. Reason: the readers are Vietnamese lawyers. The internal check table stays English and is not sent.
- Write it after wave 8. Reason: several rows say 'planned' today and would have to be written twice. If the owner wants to send it earlier, mark those rows as planned; nothing else blocks it.
- No code change in this package, also not for the browser id. Each answer that changes behaviour becomes its own OpenSpec change.
- The owner sends it. Agents send nothing outside.

**Waits for.** The answers of legal and the DPO. They also supply the seven legal texts, the operator details, the KYC consent wording and the list of prohibited goods, which nobody here can write.

## V3. Accessibility scan of the real main pages

Wave 8, size M, value medium. Covers N-22.

**Goal.** The main pages of the three apps have no serious accessibility error that a tool can find, and a new one turns a test red. Today axe-core runs in component tests of the three apps and of packages/web, without the rules for contrast, heading order and landmarks, so no real page is checked.

**Steps**

1. A step "the page has no serious accessibility violation" in e2e: it loads axe-core from the root node_modules into the page and fails on impact serious or critical, with rule, element and page in the message -> verify: a planted input without a label is reported
2. One read-only scenario per app that visits its main pages. Buyer: home, search, product, cart, checkout, login. Seller: product list, product form, orders. Admin: moderation, users. Each at desktop width, and the buyer pages also at 375 px -> verify: the first run gives the list of findings
3. Fix the findings, first in packages/web, then in the apps -> verify: green without a list of exceptions; a finding that needs a design decision goes to the owner
4. The shared helper `packages/web/ui/src/testing/axe.ts` exists. Move the two test files that still call axe-core themselves to it (`packages/web/ui/src/ui.test.tsx`, `packages/web/template/components/error-boundaries.test.tsx`) -> verify: `npm run check` in packages/web
5. FEATURES.yaml entries, the page list in e2e/README.md, and the row in section 7a -> verify: `make -C e2e features-check`

**Proof.** The scenarios are red on the pages of today where they have findings, and green after the fixes. If a page has none, a planted error proves the check.

**Depends on.** W8 (web configuration); K1 for the checkout pages

**Touches.** e2e, packages/web, apps/buyer, apps/seller, apps/admin (only the screens with findings), docs/asdlc/ASDLC-v2.md

**Risks.** A tool finds only a part of the problems; a green run is not a statement of conformance. Contrast findings can touch the tokens and so every screen.

**Decisions**

- Real pages in e2e, not each component. Reason: heading order, landmarks and contrast depend on the whole page, and the forms and shared components are covered already.
- Only serious and critical count. Reason: a check with many small findings is soon ignored.

## K1. Checkout shows only the payment methods the payment service can serve

Wave 8, size S, value medium. Covers X-35.

**Goal.** One call lists the enabled methods. No screen offers a method that cannot be paid. This closes gap G6.

**Corrections**

- Take over change C of K2: CreatePayment reads the method from the order and refuses a cash-on-delivery order. First change the e2e helpers so that an order that must be paid is placed with an online method. Size becomes M.

**Final corrections**

- Runs in wave 8. Take over change C of K2: CreatePayment reads the method from the order and refuses a cash-on-delivery order. First change the e2e helpers so that an order that must be paid is placed with an online method. Size becomes M. D6 is the only editor of the gateway README lines in this wave; merge by entry.

**Steps**

1. OpenSpec change enabled-payment-methods: deltas on payment-service-runtime, ui-cart-checkout, checkout-coherence-ui and edge-route-policy -> verify: openspec validate --strict
2. contracts payment.proto: rpc ListPaymentMethods returns repeated PaymentMethod methods. Cash on delivery is always first. Labels stay in the web apps -> verify: contract test, buf lint and buf breaking (additive)
3. payment internal/payment/provider.go: Provider gains Methods(). liveProvider returns none; fixtureProvider returns MOCK_MOMO, MOCK_BANK and MOCK_CARD. Service.ListPaymentMethods puts COD in front -> verify: unit test, an empty MOCK_DATA gives only COD
4. Service.CreatePayment (payment.go:23) refuses COD and any method the provider does not list, with FAILED_PRECONDITION and reason PAYMENT_METHOD_DISABLED. An existing transaction is still returned. Change the two rpc tests that open a payment with COD (internal/rpc/payment_test.go:65 and :115) -> verify: red rpc test, CreatePayment with MOCK_CARD and no MOCK_DATA succeeds today
5. gateway: forward ListPaymentMethods with callRead, open to visitors, not in adminProcedures -> verify: edge test, and the pinned policy set is unchanged
6. apps/buyer: replace the constant PAYMENT_METHODS (features/order/domain/checkoutParams.ts:12) and filter PAYMENT_OPTIONS (domain/paymentOptions.ts) by the server answer in PaymentOptionsGrid and resolveCheckout. An unknown or disabled ?pay= falls back to COD, and the confirm step shows that. If the call fails, offer COD only and say that online payment is not available now -> verify: vitest for the three cases
7. packages/web/template domain/payment-methods.ts takes the list as an argument in paymentOptions and parsePaymentMethod; delete row G6 in docs/frontend/gaps.md and update its test -> verify: vitest and web checks

**Proof.** Red first: the CreatePayment test above. End to end: the local stack offers four methods and an online checkout settles. With an overlay that starts payment without MOCK_DATA the checkout page offers only cash on delivery.

**Depends on.** M3 (payment.proto and the payment handler); M7 and W8 (gaps.md order)

**Touches.** contracts/platform/payment/v1/payment.proto, contexts/payment/payment/internal/{payment,rpc}, edge/gateway/internal/edge/payment.go, apps/buyer/src/features/order, apps/buyer/src/lib/gateway/payment.ts, packages/web/template/{domain/payment-methods.ts,app/(public)/shop/checkout}, docs/frontend/gaps.md, e2e, openspec

**Risks.** A direct API caller can still place an order with a disabled method. That order cannot be paid and expires after PAYMENT_DEADLINE. Only that caller is affected.

**Decisions**

- The list comes from the active provider adapter. A separate setting would be an enable flag.
- The answer is a plain list of methods. An extra 'online' field would only repeat 'not COD'.
- The order service does not call payment: payment already calls order (docs/architecture/CONTEXT_MAP.md:52), and a call back would make a circle.
- The enum names MOCK_* stay until a real adapter is written.

## C1. The staging gateway starts with its own secret and runs one canary

Wave 9, size S, value low. Covers N-06.

**Goal.** gateway-staging becomes Healthy on the local cluster, so smoke-staging and the canary can run. Today its secrets are off (infra/gitops/envs/staging/gateway.yaml, secrets.enabled false), because every Vault role is bound to namespace marketplace only (infra/gitops/platform/vault-config/vault-config.yaml:153). The SDK refuses an empty LOG_KEY_FP_SECRET when ENV is staging (packages/go/pkg/config/groups.go, LogKeyFP.ResolveFor).

**Steps**

1. OpenSpec change staging-gateway-secret (delta for deploy-runtime) -> verify: openspec validate --strict
2. Red test in infra/gitops/tests: render gateway with the staging layers. Expect a ServiceAccount, a SecretStore with role gateway, an ExternalSecret and an envFrom of gateway-env on the Rollout. Also expect no literal LOG_KEY_FP_SECRET in any values file -> verify: red today, because secrets.enabled is false
3. vault-config.yaml: bind the role of gateway, and only that role, to marketplace and marketplace-staging -> verify: a test runs the script against a stub vault command and reads the namespaces per role; every other role still has marketplace only
4. envs/staging/gateway.yaml: set secrets.enabled true and rewrite the header comment that explains why it was off -> verify: the render test is green, and the UPSTREAM_* and JWKS_URL values are unchanged
5. On kind (create the cluster first, there is none on this machine now): gitops-push, wait for the vault-config job, build and tag with release-tag, gitops-push again -> verify: Application gateway-staging is Synced and Healthy, and make -C infra/cluster smoke-staging is green
6. Publish a second staging tag while a small loop calls the search RPC through api.staging.localtest.me. The rps-sanity metric needs at least 0.1 calls per second, and /healthz alone produces no upstream metric -> verify: the Rollout passes both analysis steps
7. During one more canary, run infra/cluster/rollback.sh gateway --env staging --abort -> verify: the stable version keeps serving. Add a line to the drill log in docs/runbooks/rollback.md, which says that only the --abort path was never exercised
8. Remove the 'stays Degraded' lines from infra/gitops/README.md and infra/cluster/README.md, and N-06 from BACKLOG.md -> verify: docs-sync and repo_doctor

**Proof.** Red: the staging render test. End to end: smoke-staging is green, every Application is Healthy, and one promotion and one abort are recorded.

**Depends on.** D7 (edits release.md, the runbooks and the chart)

**Touches.** infra/gitops/platform/vault-config/vault-config.yaml, infra/gitops/envs/staging/gateway.yaml, infra/gitops/tests, infra/gitops/FEATURES.yaml, infra/gitops/README.md, infra/cluster/README.md, docs/runbooks/rollback.md, openspec/specs/deploy-runtime, BACKLOG.md

**Risks.** With one replica, a 25 percent weight is only approximate. The first Rollout skips its analysis steps, so only the second release proves the canary. Vault runs in memory: after a Vault restart the key is new and log fingerprints change.

**Decisions**

- Staging reads the same Vault path svc/gateway/config as local. Reason: both gateways are the same trust zone on one laptop, and the chart derives the path from the service name.
- No key literal in envs/staging, although it would be one line. Reason: a secret never goes into the repo.
- The automatic rollback drill and the rollback to a tag are not repeated. Reason: both are in the drill log of 2026-10-11.

## C9. A backup can be restored, and the restore is timed

Wave 9, size M, value medium. Covers N-12.

**Goal.** One command restores the newest dump of any service database, and a drill has recorded how long it takes and how much data is lost. Today a CronJob writes a dump every night (infra/gitops/platform/backup), but there is no restore command, no runbook and no test. The follow-up `add-postgres-restore-runbook`, named in the archived change of 2026-09-04, was never made.

**Steps**

1. OpenSpec change restore-drill: a delta on backup-dr with the requirements that a dump can be restored beside the live database, that a restore never overwrites it, and that a drill is recorded. The same delta corrects the text that names eight databases; the list in infra/gitops/platform/postgres/postgres.yaml has twelve -> verify: openspec validate --strict
2. Red test with throwaway Postgres and MinIO containers: create two service databases with the init.sh of postgres.yaml, write rows, run the real backup.sh from the ConfigMap, then restore -> verify: red, because there is no restore script
3. restore.sh beside backup.sh, arguments database and optional timestamp (default: the newest dump). It checks the file with gzip -t, creates `<db>_restore_<timestamp>` with the owner role of the service, and loads the dump with ON_ERROR_STOP -> verify: a cut-off dump, an unknown database and an unknown timestamp each exit non-zero and leave no database behind
4. Check after the load: the rows of every table equal the COPY rows in the dump, and the migration version is present and not dirty -> verify: the test removes one row from a restored table and the check names that table
5. Putting the copy in place is a second command with its own flag: it refuses while the service has open connections, renames the live database to `<db>_before_<timestamp>` and the copy to the live name. It deletes nothing -> verify: test, the old database is still there and the service role can read and write the new one
6. Remove the fallback list DATABASES from the backup ConfigMap and from backup.sh. It names eight databases, so using it would silently skip four -> verify: a test with an empty SERVICES exits non-zero; a GitOps test compares SERVICES with the units in units.yaml that have a db and are deployed on the cluster
7. Make target restore-drill in infra/cluster: start a backup job by hand, restore every database into a copy, check it, print the seconds per database, drop only the copies it made -> verify: run it on kind after the proof of C1
8. docs/runbooks/restore.md: when to restore, the two commands, the order (stop the service, restore, start), what is lost (up to 24 hours), and a drill log. It says that the dumps are taken one after another, so order, payment and listing can disagree after a restore: run the comparison of K15 when it exists. Events already sent to Kafka are not taken back -> verify: follow the page word for word in the drill
9. First-deploy checklist (D7): Postgres and MinIO of the cluster use emptyDir (postgres.yaml:61, minio.yaml:24), so today the dumps disappear with the pod. A real environment needs volumes and a bucket outside the cluster. Uploaded files (listing images, KYC documents) and their encryption key are not in any backup -> verify: read against the files

**Proof.** Red first: the restore test. End to end on kind: create an order through the API, back up, change the order, restore order_db into a copy and find the first state there, while the live database still has the second. The drill log has a time for each database.

**Depends on.** D7 (runbooks, first-deploy checklist); C1 only for the use of the one kind cluster

**Touches.** infra/gitops/platform/backup, infra/gitops/tests, infra/gitops/FEATURES.yaml, infra/cluster/Makefile, docs/runbooks/restore.md, docs/asdlc/release.md, openspec/specs/backup-dr

**Risks.** The local databases are small, so the measured time says nothing about real volumes; the drill proves the steps. The plan for a deploy platform per context (plans/context-deploy) changes the database roles, passwords and volumes. Whichever lands second adapts the owner role in restore.sh and the test.

**Decisions**

- Restore into a copy first, always. Reason: a wrong restore over a live database is the second accident.
- The drill is a command, not a CronJob. Reason: the cluster is not always on, and nobody would read a failed job yet.
- No point-in-time recovery. Reason: it needs WAL archiving and a real environment; a loss of up to 24 hours is accepted until there is real data.

## F5. An erased seller cannot create new shop data

Wave 9, size S, value low. Covers P2-TL-CREATEAFTER.

**Goal.** After an account is erased, a token that is still valid cannot create a listing, a bundle or a shop page.

**Corrections**

- Fix the form of the erasure mark first (SHA-256 of the user id, purged after 14 days, checked under the same lock as the write), so that F6 can use it in the same wave. Put the DPO question into the document of C8.

**Final corrections**

- Fix the form of the erasure mark first (SHA-256 of the user id, purged after 14 days, checked under the same lock as the write), so that F6 can use it in the same wave. Put the DPO question into the document of C8.

**Steps**

1. OpenSpec change `erased-seller-create-guard`: delta for domain-seller-erasure -> verify: openspec validate --strict
2. Red store tests: EraseSellerListings, then CreateCappedTx for the same seller succeeds today, because the erasure keeps no mark (internal/store/seller_erasure.go:11-63). The same for PostgresBundleRepository.Create and PostgresStorefrontRepository.Upsert, whose shop page holds a name -> verify: three red tests
3. New listing migration: erased_sellers(user_hash primary key, erased_at). The hash is the full SHA-256 of the user id -> verify: migration test
4. EraseSellerListings first takes the per-seller lock of createListingCapped (`listing-cap:` + id, listing_write_pg.go:295), then writes the mark in the same transaction as the deletes -> verify: a test runs erase and create at the same time many times; no listing, bundle or shop page is ever left
5. One shared helper takes the lock, checks the mark and returns the new store.ErrSellerErased. Use it in createListingCapped, which both CreateCapped and CreateCappedTx call, in bundle Create and in storefront Upsert; the last two now run in a transaction. The uncapped Create and CreateTx have no caller in the service; leave them, and note it in the PR. rpc/errors.go maps the error to PermissionDenied with a fixed text -> verify: the red tests are green; rpc tests for the three calls
6. ReservationSweeper purges marks older than ProcessedEventsRetention (14 days, listing/sweeper.go:37), next to PurgeProcessedEvents. An access token lives one hour by default (identity config.go:36) -> verify: a mark of 15 days is gone, one of 13 days stays
7. Add the mark and its 14 days to the DPO question on erasure in BACKLOG.md (P2-TL-LAW.4) and to the listing README, and delete the P2-TL-CREATEAFTER line -> verify: docs-sync

**Proof.** Red first: the three store tests, then the concurrent test. Once by hand on a feature env: produce UserErased for a seller as domain/seller_erasure.feature does, which revokes no session, then call CreateListing with the seller's token: refused. Add this as a step to the existing scenario only if it needs no new setup.

**Depends on.** W6 (listing migration); T6 (listing service); D5 (listing README and contract)

**Touches.** contexts/catalog/listing/internal/store, contexts/catalog/listing/internal/listing/sweeper.go, contexts/catalog/listing/internal/rpc/errors.go, contexts/catalog/listing/README.md, contexts/catalog/listing/FEATURES.yaml, openspec/specs/domain-seller-erasure, e2e/tests/e2e/features/domain/seller_erasure.feature, BACKLOG.md

**Risks.** A create that commits before the erasure event arrives is removed by the erasure itself. An image uploaded with the old token stays in storage; that belongs to P2-TL-IMAGES. Bundle and shop page writes now wait for the same lock as listing creates of that seller, which is harmless.

**Decisions**

- Plain SHA-256, no new secret: user ids are random UUIDs, so they cannot be guessed back, and the mark is deleted after 14 days. A keyed hash would add a required secret to this service.
- Guard all three create paths, not only listings, because the shop page and bundles are deleted by the same erasure.
- No call to identity on each create: it would add a dependency to every write for a window of one hour.

## F6. Privacy review of referral and new-user vouchers

Wave 9, size M, value medium. Covers P1-41.

**Goal.** The referral and voucher work has a recorded privacy review, and what it finds is fixed or sent to the DPO.

**Corrections**

- Run it in wave 9, before all new work in referral and promotion. Findings for the DPO go to the document of C8. The packages K7, K8, K9, K10, K12, K13 and P8 each record their own privacy review.

**Final corrections**

- The mark must be one function that any promotion transaction can call, not only the voucher handlers, because K8a and K8b check it too. Findings for the DPO go to the document of C8. K7, K8a to K8f, K9, K10, K12 and K13 each record their own privacy review.

**Steps**

1. Run the privacy-reviewer agent (.claude/agents/privacy-reviewer.md) on contexts/growth/referral and contexts/growth/promotion, against the archived changes 2026-11-06-q7-referral-welcome-contract, -identity-user-registered, -referral-attribution-reward, -promotion-new-user-vouchers, -frontend-referral-invite and -frontend-welcome-checklist. The scope is the code of today, not only the old diff -> verify: the output has STATUS, a row for every table column and event field that holds a user id, and FINDINGS with file and line
2. Check this candidate first; it comes from reading and is not reproduced. Referral: EraseUser deletes referral_accounts and referral_buyer_orders (store/postgres.go), but ApplyUserRegistered and ApplyOrderCompleted (attribution_pg.go) insert the raw id again without looking for an erasure. Order events come on another topic than UserErased, so a late order event needs no replay to arrive after the erasure -> verify: a store test that erases and then applies each event; it shows whether the row returns
3. The same in promotion: EraseUser deletes new_user_voucher_state (store/erasure.go), and lockState in internal/consumer/consumer.go inserts it again. Both callers use it: NewIdentityHandler for a sign-up and NewReferralHandler for a verdict from referral.events, which is another topic. Check also whether either can issue a new voucher to an erased user -> verify: the same kind of test for both handlers
4. OpenSpec change `referral-privacy-fixes` for confirmed BLOCKING findings that need no legal answer, each with its red test. For late events use the form of F5: a hashed mark written by EraseUser and checked in the insert transaction under a lock both sides take, purged after the retention of processed events. One change per unit if both need it -> verify: red tests turn green; referral and promotion suites; the referral erasure e2e group
5. Findings that need a legal basis or a period go to the DPO table of BACKLOG.md. P1-09.5, P2-TL-LAW.4 and P2-TL-LAW.5 already cover who invited whom and the ids that stay -> verify: every finding ends as fixed, a DPO row, or accepted with a reason in the PR body
6. Delete the P1-41 line from BACKLOG.md -> verify: grep

**Proof.** The PR body holds the review table and one outcome per finding. Red tests for each confirmed defect turn green. If nothing is confirmed, the package is the recorded review and the BACKLOG edit.

**Depends on.** W4, M7, D5 and D6 (all change referral or promotion; review the final code once); F5 first if possible (same form of the mark)

**Touches.** contexts/growth/referral, contexts/growth/promotion, openspec/specs/referral-user-erasure, openspec/specs/promotion-user-erasure, BACKLOG.md

**Risks.** The size of the fixes is not known before the review. If they need more than the hashed mark, take them as a second change. A mark that is purged after 14 days does not stop an event replayed later than that; say so in the README.

**Decisions**

- One review after the last planned change, not one now and one later.
- The review is technical. It does not replace the DPO, and the plan does not wait for the DPO to start it.
- No feature review again: the e2e groups for this work were recorded as green on 2026-11-06.
- No shared package for the mark: three small tables in three databases are simpler than a new SDK feature.

**Waits for.** The legal basis and the retention of invitation records need the DPO's and legal answers to P1-09.5, P2-TL-LAW.4 and P2-TL-LAW.5.

## K2. Online payment through a provider: redirect, signed callback, status check

Wave 9, size L, value medium. Covers P2-Q29.

**Goal.** Buyers pay through a provider-shaped flow inside the real payment service. The mock provider uses the same code path that a real one will use: start, redirect, signed callback, lost callback, late money, double payment.

**Corrections**

- Keep changes A and B only. Do not start before K1 is merged. Nothing here may connect to real money before K3 is merged.

**Final corrections**

- Keep changes A and B only. Put the rule 'a total of 0 is settled at once' into one function that writes the transaction and the PaymentSettled row without a provider and without an attempt; K8c calls it from OrderPlaced and deletes the branch in StartPayment. StartPayment must accept a part of a checkout. Nothing here may connect to real money before K3 is merged.

**Steps**

1. Three OpenSpec changes that merge one after the other: A payment-provider-flow (backend, additive), B checkout-provider-redirect (buyer screens), C payment-method-from-order. A new ADR 'Payment provider port and callbacks'. Deltas on payment-service-runtime, unpaid-order-payment, payment-access-control, edge-route-policy, gateway-log-privacy, checkout-coherence-ui and ui-cart-checkout -> verify: validate --strict for each
2. A: provider port in internal/payment/provider.go replaces Settle: Start(attempt) gives redirect_url and provider_ref; VerifyCallback(query, headers, body) gives a verified result {attempt_id, provider_txn_id, amount, outcome}; Ack(result) gives the HTTP answer the provider expects; Query(attempt) gives the state. liveProvider refuses all of them -> verify: one contract test suite that every adapter must pass
3. A: payment migration (next number after M3): payment_attempts(id, buyer_id, method, amount, status STARTED|SUPERSEDED|FAILED|EXPIRED|SETTLED, provider, provider_ref, expires_at, next_check_at); payment_attempt_items(attempt_id, transaction_id, amount); provider_receipts(provider, provider_txn_id, attempt_id, amount, status RECEIVED|DONE, received_at), primary key on the first two; unmatched_money(id, receipt, transaction_id or empty, amount, reason) with a deterministic id; mock_provider_payments, written only by the mock adapter -> verify: migration test
4. A: new RPC StartPayment(order_ids 1 to 20). The method is read from the orders, never from the request. All orders belong to the caller, are PENDING, have the same online method and the same non-empty checkout_id (or it is one order). A COD order is refused. The amount is the sum of the order totals. expires_at is the earlier of now + 15 minutes and the first payment_due_at. The same set of orders returns its open attempt. Another set that shares an order marks the old attempt SUPERSEDED, under locks on the transactions in id order. A total of 0 (a voucher can cover the whole order) is settled at once without the provider. New RPC GetPaymentAttempt for its buyer or an admin -> verify: rpc tests for a foreign order, a COD order, mixed checkouts, a repeat, an overlapping set, total 0 and an expired order
5. A: callback core Service.ApplyProviderResult, step 1: insert the receipt by provider transaction id and commit before anything else. A failed outcome never undoes a receipt. A wrong amount settles nothing; the received amount becomes one unmatched_money row. A second real payment for the same attempt has another provider transaction id and becomes unmatched too -> verify: tests for a bad signature, a wrong amount, a replay, a double payment, and 10 parallel callbacks: one receipt
6. A: step 2, for each item: read the order again as ProcessMockPayment does (payment.go:134-155). PENDING: settle through the existing settlePaid with its PaymentSettled row. CANCELLED, already paid or no longer pending: one unmatched_money row and nothing settled. Order service down: the receipt stays RECEIVED and is retried. Money for an EXPIRED or SUPERSEDED attempt takes the same path -> verify: Postgres tests for a two-shop attempt with one cancelled order, a crash between the two steps, and late money
7. A: sweep with lifecycle.Every, once a minute, FOR UPDATE SKIP LOCKED: finish RECEIVED receipts; call Query for STARTED and SUPERSEDED attempts older than 5 minutes; close attempts past expires_at + 15 minutes after a last Query. The provider call runs outside the database transaction -> verify: test, a lost callback still settles; two replicas settle once
8. A: gateway: plain route /api/payments/callback/{provider} (GET and POST, 64 KB body limit, own rate limiter) in server.go beside POST /api/track. It forwards the raw request to a new internal RPC HandleProviderCallback as service principal and returns the answer that payment built. The log line has no query and no body -> verify: edge tests for an unknown provider, body size and log content; HandleProviderCallback is not routed for browsers
9. A: mock adapter: HMAC-SHA256 with a local-only key in compose, required when the mock is active. New RPC CompleteMockPayment(attempt_id, outcome SUCCESS, FAILURE, CALLBACK_LOST or WRONG_AMOUNT) for the attempt's buyer, refused without MOCK_DATA. It writes mock_provider_payments, signs a callback, sends it into the same HandleProviderCallback code and returns the signed query, so a test can replay or change it. ProcessMockPayment keeps its shape and becomes a wrapper: one attempt for one transaction, then the same signed callback -> verify: the payment suite and the e2e payment features stay green without edits
10. B: apps/buyer: 'Thanh toán' calls StartPayment and follows redirect_url. The simulator moves to /checkout/pay/mock/[attemptId]. /checkout/pay/return polls GetPaymentAttempt and never believes URL parameters. One attempt covers all unpaid orders of the checkout, so the 'Thanh toán đơn tiếp theo' step (app/(checkout)/checkout/pay/[id]/page.tsx:124-137) disappears. redirect_url must be our own origin or a host the adapter names -> verify: vitest for paid, failed, expired, partly cancelled and still waiting
11. C: CreatePayment takes the method from the order and refuses a COD order. Today a COD order can be paid online, because the method comes from the request (payment.go:23-73). e2e pays COD orders this way (support/oic_order_support.py:229 and :271-289), so change the shared helpers first: an order that must be paid is placed with an online method -> verify: red rpc test; all e2e features that use put_in_status or mock_pay stay green

**Proof.** Red first: a checkout with two shops needs two payments today, and a COD order can be paid online. End to end through the gateway: (1) two shops, one payment, both orders PAID; (2) the same callback twice settles once; (3) a changed signature is refused and nothing changes; (4) CALLBACK_LOST settles after the sweep; (5) one order cancelled while the payment is open: the other is PAID and one unmatched_money row holds the rest.

**Depends on.** K1; M3 (payment owner before this); W8 and D6 (compose)

**Touches.** contracts/platform/payment/v1/payment.proto, contexts/payment/payment (payment, store, rpc, config, app, migration), edge/gateway/internal/edge/{server.go,payment.go}, apps/buyer checkout pay pages and features/payment, infra/compose/services.yaml, e2e payment helpers and one new feature, docs/adr, openspec

**Risks.** This is the largest package here and it touches money. The callback is a public route: the signature is the only proof, and a provider sends everything from a few addresses, so its rate limit must be separate. Between K2 and K3 unmatched money waits in a table; with mock money nobody loses anything, but K3 must be merged before any real provider.

**Decisions**

- The buyer pays once for the whole checkout. Paying shop by shop invites a stop halfway, and the item table still allows one order alone.
- Received money is recorded before orders are touched, one row per provider transaction. Otherwise an outage of the order service or a double payment could lose money.
- The secret and the signature check live in payment. The gateway only carries bytes (its rule: no business logic).
- The mock lives in the real service behind MOCK_DATA=payment-provider, which strict environments already refuse.
- ProcessMockPayment stays as a wrapper: about ten e2e and unit helpers use it, and no contract message must be deleted.
- The new tables keep buyer_id like payment_transactions does; account erasure changes neither.
- No card data enters this system; the buyer types it at the provider.

**Waits for.** Nothing for the mock flow. Real money needs what K5 lists.

## P10. Repair missing listing tags after an AI outage

Wave 9, size S, value low. Covers C-14.

**Goal.** A listing indexed while the AI service was down gets its tags and variant attributes without a new event.

**Corrections**

- Keep the sweep interval as a code default, as VECTOR_SWEEP_INTERVAL does, and set a short value only in an e2e overlay. Then infra/compose/services.yaml is not touched.

**Final corrections**

- Keep the sweep interval as a code default and set a short value only in an e2e overlay. Then infra/compose/services.yaml is not touched.

**Steps**

1. OpenSpec change tag-repair-sweep: deltas for tag-taxonomy-enrichment and search-service-runtime -> verify: openspec validate --strict
2. Keep the variants. Today a failed classify call sets only TagsPending (internal/events/listing.go, classifyDoc), and the write script keeps the old skus (document_write.go, writeScript), so a new listing has no variants and a changed one keeps old prices. On failure, write skus with id, code, name, price and stock from the event and an empty attrs list -> verify: red handler test: a failed call keeps every variant of the event
3. writeScript: while tags are pending, keep the old facet_tags as today, take the new skus, and copy attrs from the old sku with the same variant_id -> verify: OpenSearch integration tests: old attributes survive an outage, a removed variant disappears, a new price is stored
4. index: PendingTags(after, limit) and SetTags(p, tags, skus) with the same sequence-number check as SetVector, so a newer event or stock change always wins and the next run tries again. SetTags sets tags_pending to false -> verify: integration test: an update between read and write is not overwritten
5. New package internal/tagsweep built like internal/vectorsweep: pages of 100, stop after 5 failures in a row, continue at the same place. It classifies from title, description, category and the stored skus, runs with lifecycle.Every in RunIndexer, and has its own interval setting like VECTOR_SWEEP_INTERVAL -> verify: sweeper tests for healed, skipped, outage and resume
6. Log one line with counts per run, without titles, and add the sweep and the setting to the README -> verify: docs-sync

**Proof.** Red first: a document with tags_pending stays that way after a sweep run. End to end: stop the AI service, create a listing with two variants through the API, start the service again, and find the listing with a tag filter and a variant filter without editing it.

**Depends on.** W7; D5; D6

**Touches.** contexts/catalog/search/internal/{events,index,app,config}, contexts/catalog/search/internal/tagsweep (new), infra/compose/services.yaml, e2e/tests/e2e/features/search, openspec/specs

**Risks.** A renamed variant keeps its old attributes until the sweep runs. Copying attrs inside the script changes nested values, so prove it against a real OpenSearch, not a fake.

**Decisions**

- Store the plain variants in the existing skus field. A second field for waiting variants is not needed, no mapping changes, and stock events keep the skus current during the outage.
- No call to the listing service: it would add a new call direction for a rare repair.
- Two small sweepers instead of one shared framework. They share no data and fail for different reasons.

## P3. An admin can show a hidden review again

Wave 9, size L, value medium. Covers P1-13.

**Goal.** A wrong hide can be undone. The review, the shop rating, search, analytics and the recommendation features all return to the right state.

**Corrections**

- Add infra/gitops/platform/featurestore to the touched files, because it names als_interactions@v3. Leave infra/compose/services.yaml alone: it names no feature version today.

**Final corrections**

- Add infra/gitops/platform/featurestore to the touched files, because it names a dataset version. Leave infra/compose/services.yaml alone. Its feature versions are final now, because P4 makes no new ones.

**Steps**

1. OpenSpec change review-unhide: deltas for review-moderation, review-hidden-event, analytics-review-hidden, hidden-review-exclusion, governed-datasets and review-ui -> verify: openspec validate --strict
2. contracts/platform/engagement/v1: UnhideReview(review_id, reason), ListHiddenReviews(listing_id, page) with hidden_at and reason but without the moderator id, and the event ReviewUnhidden{review_id, listing_id, unhidden_at} without user or moderator -> verify: buf lint; a contract test on the event fields
3. engagement store: UnhideReview takes lockListingRating, clears hidden_at, hidden_by and hide_reason, and enqueues ReviewUnhidden and ListingRatingChanged in one transaction. Unhiding a visible review changes nothing and sends nothing -> verify: Postgres tests: twice gives one event; a failed enqueue rolls back; the rating summary returns to its old value
4. Use clock_timestamp() taken after the lock for both hide and unhide. HideReview uses now() today (internal/store/review.go:319), which is the start of the transaction, so an action that waited for the lock could get an earlier time than the one it undoes -> verify: concurrent test: the later action always has the later time
5. engagement service: audit first with action review.unhide and a required reason of 1 to 500 characters, as HideReview does -> verify: audit down means UNAVAILABLE and no change; a non-admin gets PERMISSION_DENIED
6. edge/gateway: forward both RPCs and require the admin scope in policy.go -> verify: edge policy tests like policy_edge_hidereview_test.go
7. analytics: map ReviewUnhidden to a new fact review_unhidden in internal/events/engagement.go, and store its review_id in duckdb/facts.go -> verify: mapping and writer tests; review_created and review_hidden rows stay untouched
8. featurestore: item_popularity@v3 and als_interactions@v4. A review counts as hidden only when its latest hide or unhide up to $as_of is a hide; on equal times it stays hidden. Today any review_hidden row excludes it forever (item_popularity_v2.sql, als_interactions_v3.sql: NOT EXISTS). Delete the two old versions and regenerate features.lock -> verify: pytest: hide, unhide, hide again, and an as_of between two of them; a review without a review_id still counts
9. Move all readers to the new versions: recsys config.py, two_tower/stage.py, ranker/contract.py FEATURE_VIEWS, the AI service's recommendation contract, compose and GitOps where they name a version, and the e2e constant from T4 -> verify: test_ranker_contract, the default-path test from T4 and the GitOps tests
10. apps/admin /admin/reviews from W5: add a 'Đã ẩn' view with reason and date and a 'Hiện lại' dialog with a reason, and remove the text that says hiding cannot be undone -> verify: page and dialog tests

**Proof.** Red first: a feature test with a hide followed by an unhide, which excludes the review today, and a Postgres test for UnhideReview. End to end: an admin hides a review and shows it again. The buyer page, the rating summary and the search rating return to the earlier values, the audit log has both entries, and after an export and a feature run the review counts again.

**Depends on.** T4; W5; M5; D5

**Touches.** contracts/platform/engagement/v1, contexts/community/engagement, contexts/analytics/analytics/internal/{events,warehouse}, contexts/ai/featurestore/registry, contexts/ai/recsys, contexts/ai/ai (recommendation contract), edge/gateway/internal/edge, apps/admin, infra/compose/services.yaml, infra/gitops/platform/recsys, e2e/, openspec/specs

**Risks.** Analytics skips an event type it does not know, so an unhide sent before the new analytics runs is lost for good; build and start both together. New feature versions mean the local feature volume, Redis keys and the promoted model must be rebuilt once after the merge.

**Decisions**

- A new event and fact, not an edit of the old fact. The history stays append-only and an older as_of still gives the older answer.
- Admin only, with a reason and an audit entry, the same as hide.
- A separate admin RPC lists hidden reviews. The public ListReviews keeps hiding them from everybody, as its tests require.

## C2. Only declared callers reach a service: network policies on in the cluster

Wave 10, size M, value medium. Covers S-01.

**Goal.** A pod that is not a declared caller cannot open the port of a chart service or of analytics. Today the switch is off (infra/gitops/envs/local.yaml, networkPolicy.enabled false; only ai turns its own policy on). Turning it on as it is would break the site: services/gateway.yaml has no allowFrom, so its policy would admit only ingress-nginx (chart/templates/networkpolicy.yaml) and block the web apps, which call http://gateway:8080 (services/buyer.yaml:16). The test skips services with an empty list (infra/gitops/tests/test_audit_wiring_manifests.py, 'if not allowed: continue'), so nothing shows this today.

**Corrections**

- State the rule for later packages: a new call needs its allowFrom entry in the same PR, because the test now expects exact lists.

**Final corrections**

- State the rule for later packages: a new call needs its allowFrom entry in the same PR, because the test expects exact lists. The xu chain adds no new call direction: order already calls promotion.

**Steps**

1. OpenSpec change cluster-network-policies (deltas for deploy-runtime and ops-cockpit), with an amendment of ADR-0010: compose stays exempt, the kind cluster does not -> verify: openspec validate --strict
2. Red test: render every service with envs/local.yaml and the switch on. The gateway policy must admit ingress-nginx, buyer, seller and admin. Remove the 'if not allowed: continue' skip -> verify: red on gateway
3. services/gateway.yaml: allowFrom [buyer, seller, admin]. Tighten the caller test from 'nothing missing' to 'exactly the callers of units.yaml plus a named extra list', where the only extra is prometheus for ai -> verify: adding a stray caller makes the test red
4. chart: new value networkPolicy.edgeNamespaces. Where allowFrom holds gateway, also admit app=gateway from these namespaces. Set [marketplace-staging] in envs/local.yaml -> verify: render test. Change the deploy-runtime sentence that leaves out a caller in another namespace
5. platform/analytics/consumer.yaml: NetworkPolicy for app analytics with port 50059 from the gateway (both namespaces) and 9109 from prometheus, which scrapes it (platform/monitoring/prometheus.yaml:225-228). ga4-relay.yaml: a policy without ingress peers -> verify: manifest test
6. envs/local.yaml: networkPolicy.enabled true. Remove the own switch of ai. envs/e2e.yaml keeps it off, as its test asks. Update tests/golden/verification.with-liveness.yaml, because it is rendered with envs/local.yaml -> verify: gitops tests, and the golden diff shows only the new policy
7. New infra/cluster/netpol-check.sh with target netpol-check. It starts an unlabelled pod from an image already in use (postgres:16-alpine), tries each guarded port and expects a timeout. It also expects opensearch:9200 to answer, which proves that the probe itself works -> verify: before the switch it reports open ports, after the switch none
8. Run make smoke and make smoke-staging with the policies on -> verify: both green, prometheus shows ai and analytics up, no pod restarts from probes
9. Update ADR-0010, the known gaps of infra/gitops, the first-deploy checklist and BACKLOG.md -> verify: docs-sync

**Proof.** Red: the gateway render test, and netpol-check on the cluster before the switch. Green: netpol-check finds no open guarded port while both smoke runs pass.

**Depends on.** C1 (smoke-staging must be green to prove the staging peer); T5 (edits the analytics manifests); T8 (calls of ai in units.yaml); D7

**Touches.** infra/gitops/chart, infra/gitops/envs/local.yaml, infra/gitops/services/gateway.yaml, infra/gitops/services/ai.yaml, infra/gitops/platform/analytics, infra/gitops/tests, infra/gitops/FEATURES.yaml, infra/cluster/Makefile, infra/cluster/netpol-check.sh, docs/adr/0010-service-zero-trust.md, docs/asdlc/release.md, openspec/specs/deploy-runtime, openspec/specs/ops-cockpit

**Risks.** The installed kind is v0.32.0. Its network plugin should enforce policies, but this was not run here; netpol-check decides it. Postgres, Redpanda, Valkey, OpenSearch, MinIO and Vault stay open to every pod, so a hostile pod could still publish events or read a store. The ADR must say this. kubectl port-forward does not prove a policy, so the check uses a real pod.

**Decisions**

- The policies are on for the local cluster and not only for a future environment. Reason: a switch that nobody runs is not proven.
- buyer, seller and admin accept only the ingress controller. Reason: no service calls them.
- Policies limit the caller, not the port. Reason: the ports of one pod have the same callers. analytics is the exception.

**Waits for.** Service identity (mTLS) and broker authentication with topic ACLs. Both are needed before untrusted workloads share a cluster. They need a real shared cluster, a certificate issuer and a broker with authentication. Run netpol-check again there, because its network plugin may differ from kind.

## F1. Analytics jobs finish and catch up: GA4 import and listing replay

Wave 10, size M, value medium. Covers N-02, N-08, P1-50.

**Goal.** A failed GA4 day is imported later without a human, only the pod itself can start an import, and the listing replay always ends.

**Steps**

1. Two OpenSpec changes, so either can merge alone: `ga4-import-catch-up` (delta for ga4-export-import, whose requirement at spec.md:154 fixes the trigger to METRICS_ADDR and one run per day; also the lines in analytics-service-runtime and repo-coherence that name the setting) and `listing-replay-ends` (analytics-service-runtime) -> verify: openspec validate --strict
2. N-02: consumer.go:183-199 mounts ga4import.TriggerHandler on the same listener as /metrics (`:9109`), and the handler (importer.go:65-90) checks no caller. Give it its own lifecycle.HTTP listener. Replace GA4_IMPORT_TRIGGER_URL (config.go:129) by one setting GA4_IMPORT_TRIGGER_ADDR, default `127.0.0.1:9110`; the server listens on it and the CLI (cli.go) builds its URL from it. Settings.Validate refuses an empty address and one that is not loopback -> verify: red app test: POST /internal/ga4import on the metrics address answers 200 today and must be 404; the CLI against the loopback address still imports; a config test refuses `:9110` and `0.0.0.0:9110`; METRICS_ADDR empty no longer switches the trigger off
3. TriggerHandler refuses today and any later date (UTC) with 400, because an unfinished day would be recorded as done and never fetched again -> verify: handler test for yesterday, today and a future day
4. N-08: add Importer.MissingDays(ctx, now): the days from now-7 to yesterday that have no row in ga4_import_runs, oldest first. Yesterday counts only after GA4_IMPORT_AT. ga4import.Run writes that row only on success (ga4import.go:78), so no new table is needed; an empty export that succeeded has a row -> verify: red test with runs for days 1, 2 and 4: day 3 is returned; before 03:30 yesterday is not returned
5. Replace Importer.RunScheduler and NextRun (importer.go:92-130) by one hourly lifecycle.Every with RunAtStart that imports each missing day. One failed day does not stop the others. A pass does nothing when no dataset and no mock is set. One WARN per pass with the missing dates. Pass the clock in, so no test sleeps. An invalid GA4_IMPORT_AT now fails in Settings.Validate instead of disabling the scheduler with a log line -> verify: red test: the source fails on day 3 once, and after the next pass day 3 has its rows and one run row; a restart after two days of downtime imports both days; with nothing configured no source is opened
6. P1-50, one rule for every kind of gap: listing_replay.go:98 removes a partition only when it sees the record at end-1. Poll with a limit; when 20 s pass without a record, call listOffsets again. A broker error fails the job. If the broker answers, finish and log a WARN per open partition with its last offset seen and its end offset. Tell the poll limit apart from the job's own context, and call AllowRebalance on every path -> verify: red test on the Redpanda testkit: a committed transaction leaves its marker as the last offset; the replay runs into the test limit today and must end with success, all records applied and one WARN
7. The 20 s start only after the group has assigned partitions (kgo.OnPartitionsAssigned). After a crashed run the broker can hold the old member for its session timeout; a clock from the start would then report success with nothing read. No assignment within 2 minutes is an error -> verify: unit tests with a fake clock and fake lookup: silent before assignment does not finish; silent after assignment ends with the WARN; a failing lookup returns the error; the existing replay tests stay green
8. Update the settings table and the import section of the analytics README, FEATURES.yaml, infra/gitops/FEATURES.yaml and the .env.example line (the owner edits it if the hook blocks) -> verify: internal/docs tests, make check-env and e2e/scripts/tests/test_gitops_ga4.py, with one more check that port 9110 is in no Service or containerPort

**Proof.** Red first: the trigger on the metrics port, the failed day that never returns, and the replay that hangs behind a transaction marker. End to end: tracking/ga4_export_import.feature on a feature env with ga4-fixture.override.yaml. Then once by hand on the same throwaway env: copy in a fixture for the day before yesterday, restart analytics and see it imported without the CLI.

**Depends on.** T5 (rewrites app/consumer.go and the listing handler, and removes the warehouse driver checks); M5 (same analytics files)

**Touches.** contexts/analytics/analytics/internal/ga4import, contexts/analytics/analytics/internal/app/consumer.go, contexts/analytics/analytics/internal/app/listing_replay.go, contexts/analytics/analytics/internal/config, contexts/analytics/analytics/README.md, contexts/analytics/analytics/FEATURES.yaml, infra/gitops/FEATURES.yaml, e2e/scripts/tests/test_gitops_ga4.py, openspec/specs/ga4-export-import, openspec/specs/analytics-service-runtime, openspec/specs/repo-coherence

**Risks.** A quiet topic and a slow broker look the same for 20 s. The second lookup covers a broker that is down, not one that is only slow. The WARN shows it and a rerun is harmless: the group never commits (kafkax.go:184) and UpsertListingSellers is idempotent. In fixture mode, and in the first week after a property is linked, older days do not exist, so one WARN per hour is normal then.

**Decisions**

- A loopback listener instead of a token. The only caller already runs in the same container, so no new secret has to be made, stored and rotated.
- One address setting for server and CLI, not an address and a URL that can disagree. Nothing is deployed, so the old name is dropped.
- An hourly pass instead of an exact daily timer. GA4_IMPORT_AT becomes `not before`; the import can start up to an hour later, which nobody notices.
- Catch up 7 days, as a constant. Older days are imported by hand with the CLI. T5 deletes sessions after 13 months, far outside this window.
- Missing days come from ga4_import_runs; no retry table.
- The replay has one end rule, not a second one for control records: transactions and compaction are both not set up, and 20 s more in a one-off job do no harm.
- Not folded into T5: T5 already has eight steps and must merge before M5.

**Waits for.** Nothing to build. Proof against a real BigQuery export needs a GA4 property linked to BigQuery and credentials for the project.

## F4. The follow feed ignores listing events that are too old

Wave 10, size S, value low. Covers S-13.

**Goal.** Replaying old listing events cannot put a deleted listing back into the follow feed.

**Steps**

1. OpenSpec change `follow-feed-event-order`: delta for engagement-sdk-runtime, the requirement on seller_listings -> verify: openspec validate --strict
2. Red store test: UpsertSellerListing at time 1, RemoveSellerListing at time 2, UpsertSellerListing at time 1 again. The row comes back today, because the delete leaves nothing behind (follows_pg.go:170-214) -> verify: red
3. New engagement migration: seller_listing_events(listing_id primary key, last_event_at). RemoveSellerListing takes the event time too. In one transaction both store functions upsert that row `WHERE last_event_at <= new`; when no row was changed, they return without touching seller_listings. seller_listings.created_at keeps its first value as today -> verify: the test of step 2 is green; an old removal does not take out a listing that was published later; the same event twice changes nothing; two calls at once for one listing end with the newer one
4. ListingEventHandler (events/listing.go:61-105) passes env.occurred_at. It no longer replaces a missing time by now(), because that would make an old event look new: an event without a time is applied only when the listing has no stored time, as in search -> verify: handler tests with and without the time
5. Update the FeedStore interface, storetest/engagement.go, countingStore in events/consumer_test.go, the first bullet of `Known gaps` in the README and the FEATURES entry -> verify: engagement suite, features check, docs-sync

**Proof.** Red first: the store test above, then a handler test with publish, delete and the old publish record sent again. Once by hand on a feature env: publish and delete a listing of a followed seller, send the captured publish record to listing.events again, and the followed listings stay empty. No new e2e scenario; the store and handler tests prove the rule.

**Depends on.** D5 (removes the ListingStatusChanged case from the same handler); T3 (last other change in engagement)

**Touches.** contexts/community/engagement/internal/events, contexts/community/engagement/internal/store, contexts/community/engagement/README.md, contexts/community/engagement/FEATURES.yaml, openspec/specs/engagement-sdk-runtime

**Risks.** The new table grows by one small row per listing and is never purged. It holds a listing id and a time, no user id. Event times come from the listing service clock; two replicas with different clocks could reorder events that are milliseconds apart.

**Decisions**

- Its own change after D5, not part of D5: D5 only deletes code, this one adds a migration and a rule.
- Store the last event time for every listing, not only for deleted ones. It costs the same and also stops an old hold from hiding a live listing.
- No purge: a purge would open the gap again for a replay from the start.
- No backfill of old rows: there is no real data, and the first event of each listing fills its row.

## F7. E2e uses the real Langfuse, and one Google stub

Wave 10, size M, value medium. Covers N-09.

**Goal.** The tests fake only what belongs to an outside company and cannot run here.

**Corrections**

- Only the Langfuse and Google parts remain; the chat picture is in D4.

**Final corrections**

- Only the Langfuse and Google parts remain here; the chat picture goes to D4.

**Steps**

1. The chat inbox picture is not done here: it folds into D4 step 6, whose goal is already that the suite fakes no image it can upload. D4 uploads the PNG in listing_with_picture (chat_room_steps.py:45), sends size_bytes, uses the returned key and deletes the page.route in inbox_shows_listing -> verify, in D4: chat/chat_thread_listing.feature is green, and red when the upload is left out
2. PR 1, trace scenario: apr_tracing_steps.py points ai at the fake through llm-fake-langfuse.override.yaml. Tag ai/llm_tracing.feature @needs_langfuse, use langfuse-local.override.yaml and read the trace back from the real API with langfuse_support, by request id. Rewrite the scenario text that names the fake endpoint -> verify: the trace holds the request id and the pseudonym, and the raw buyer id is nowhere in the JSON of the trace and its observations
3. PR 1, guard scenarios: assistant_guard, assistant_arms and assistant_metrics read traces through assistant_guard_support.trace_view (apr.fake_ingested at lines 323 and 332) and set E2E_LANGFUSE_URL to llm-fake (line 368). Read tags, metadata and outputs from the real API instead. Change the dummy keys in assistant-guard.override.yaml to the local Langfuse keys, else the real one answers 401 -> verify: the three groups are green with the langfuse profile
4. The fake also serves a prompt to ai (PROMPT_PATHS, server.py:463). Against the real Langfuse ai gets the stored prompt, or falls back when there is none. Fix which one the guard scenarios use, and run them on a Langfuse without the evaluators of langfuse-setup, or the judge call counts change -> verify: `the judge received exactly N requests` stays green twice, once after llm_judge.feature ran on the same env
5. PR 1, last: delete from llm_fake/server.py the Langfuse routes (/api/public/*, /_ingested, /_prompt_gets), _record_ingest and the OTLP decoder (_pb_fields to _otlp_events), with tests/test_otlp_ingest.py, the matching cases in test_guard_judge.py and e2e/unit/test_llm_fake.py, apr.fake_ingested, llm-fake-langfuse.override.yaml and its README rows -> verify: grep for _ingested, _prompt_gets and llm-fake-langfuse is empty; unit tests of the fake are green
6. PR 2, Google: keep one stub. world.py:25-39 and ga4_datalayer_steps.py:37-56 hold two copies of the host pattern and the answers. Move them to support/google_stub.py, which also records the requests -> verify: ga4_datalayer, ga4_destination and consent groups are green
7. PR 2, the local GA4 endpoint (Ga4Mock in ga4_relay_support.py) answers 204 to anything. Let it check each purchase against the documented limits of the Measurement Protocol: event name, number of events and parameters, required fields of `purchase`. Look the limits up in Google's documentation when building -> verify: unit test with one valid and three broken payloads; the relay scenarios are green
8. Update e2e/README.md and e2e/compose/README.md with the list of fakes that stay and why, and delete the N-09 line -> verify: read against the files

**Proof.** The tracing, guard and GA4 e2e groups are green on a feature env, the first two without a faked trace store. Red check: with Langfuse stopped, the trace scenario fails.

**Depends on.** D4 (takes the chat picture); T5 (GA4 relay); T7 (central mask and trace flush in ai)

**Touches.** e2e/tests/e2e/step_definitions/{apr_tracing,ga4_datalayer,assistant_guard,assistant_arms,assistant_metrics}_steps.py, e2e/tests/e2e/support/{world,assistant_guard_support,apr_support,langfuse_support,ga4_relay_support}.py, e2e/tests/e2e/features/ai, e2e/fakes/llm_fake, e2e/compose, e2e/unit/test_llm_fake.py, e2e/README.md

**Risks.** The Langfuse stack is heavy for this machine. Run these groups alone, one env at a time; the overlay run already stops the profile afterwards. Langfuse stores traces with a delay, so the steps must poll with a limit. T7's mask must not hide the tags and metadata the guard scenarios read.

**Decisions**

- llm-fake and tei-fake stay: they stand for outside model providers and are the default in standing.yaml.
- The browser never calls the real Google in tests: a test run must not write into a real property.
- Two PRs, Langfuse and Google; each can merge alone.

**Waits for.** Proof against the real Google needs a GA4 property, its API secret and measurement id, a published GTM container, and the DPO's answer to P1-09.3. Then send one purchase to Google's validation endpoint by hand and record the result in the first-deploy checklist (D7).

## K11. Sellers edit price and stock in the product table

Wave 10, size M, value medium. Covers P2-Q35.

**Goal.** A seller changes price and stock of many products on one page and saves once. Each row reports its own result.

**Steps**

1. OpenSpec change bulk-offer-edit: deltas on listing-write, listing-stock-edits and ui-seller -> verify: validate --strict
2. contracts: rpc BatchUpdateOffers(items, 1 to 50, no listing and variant pair twice). An item has listing_id, optional variant_id, optional price with a required expected_price, and optional stock_delta with a required expected_stock. The answer has one result per item: OK with the new values, or a reason CONFLICT, STOCK_BELOW_ZERO, LOCKED, NOT_FOUND or INVALID -> verify: contract test
3. listing store: a narrow UPDATE of price and updated_at WHERE id, seller_id, a status that is not locked (banned or held) and price = expected_price, plus the existing applyListingStockDelta and applyVariantStockDelta. One transaction and one ListingChanged row per listing, so items of one listing succeed or fail together -> verify: Postgres tests: a stale price gives CONFLICT and writes nothing; a sale at the same time and a restock both survive; one bad listing does not stop the others
4. Repeat safety: a stock delta sent twice would count twice, and the price check alone does not stop a stock-only repeat. The call carries an idempotency_key per save; the first result per seller and key is stored for a day and returned again -> verify: red test, the same request twice adds stock once
5. rpc: scope listing.write; another seller's listing answers NOT_FOUND. Price limits are the ones UpdateListing uses. A price change does not start a new review, the same as in resolveSellerUpdate, where only title, description and category do. An admin follows the owner rule here -> verify: rpc tests
6. gateway: forward with callWrite, no automatic retry -> verify: edge test
7. apps/seller ProductTable: button 'Sửa nhanh' turns price and stock into inputs; a row with variants opens to its variants. The screen sends stock as typed minus shown and keeps the same key until it has an answer. Changed rows are marked, one bar saves or discards, and errors stay on their rows with the new server value. Leaving with changes asks first -> verify: vitest for mixed results, a conflict, a lost answer and keyboard use; axe check

**Proof.** Red first: no narrow call exists, and UpdateListing replaces the whole listing. End to end: a seller changes three products, one of which another tab changed before; two rows are saved, one shows the conflict, and the buyer page shows the new prices.

**Depends on.** W6, T6 and D5 (listing.proto order)

**Touches.** contracts/platform/listing/v1/listing.proto, contexts/catalog/listing/internal/{listing,store,rpc} and a migration for the stored results, edge/gateway/internal/edge/listing.go, apps/seller/src/features/seller/{ProductTable,ProductList}.tsx and actions, e2e, openspec

**Risks.** 50 price changes send 50 ListingChanged events and possibly many price-drop notifications, the same as single edits. The edit covers one page, not the whole catalogue.

**Decisions**

- Inline, no CSV (owner's earlier choice).
- A new narrow call instead of 50 UpdateListing calls: UpdateListing replaces the whole listing and could overwrite edits made in the form.
- expected_stock is only for the message on the row. A sale in between is not a conflict, because the delta still gives the right stock.
- Results per listing, not all or nothing: one conflict should not lose 49 edits.

## K13. Share links: one row per link, owners can delete, unused ones end

Wave 10, size S, value low. Covers S-54.

**Goal.** The share_links table cannot grow by repeated clicks on 'Chia sẻ'. A user sees and deletes own links. Referral links are never removed by the system.

**Corrections**

- It now lands before K7. Drop the dependency on K7; K7 takes the next referral migration number.

**Final corrections**

- Runs in wave 10, before K7. Drop the dependency on K7.

**Steps**

1. OpenSpec change share-link-lifecycle: deltas on sharing-service and frontend-referral-invite -> verify: validate --strict
2. referral migration: share_links.dedupe_key TEXT NULL, unique, and last_used_at, filled with created_at -> verify: migration test
3. CreateShareLink computes dedupe_key in Go as a hash of creator, target type, target id and the sorted utm pairs, with a length before each part so that two different sets cannot give one text. The insert has two unique columns: a conflict on the key returns the stored row, a conflict on short_code retries with a new code. Logged-out visitors share one row per target and utm -> verify: red test, 20 parallel calls create one row; another utm creates a second; a forced short_code collision still works
4. EraseUser clears dedupe_key together with created_by (store/postgres.go:187). Otherwise the blanked row keeps a hash of the user id -> verify: erasure test with a visitors' row for the same target present
5. Resolve updates last_used_at in the UPDATE it already does. A daily job deletes rows with created_by '' and target_type other than 'referral' that were not used for 180 days; blanked rows of erased users count as such -> verify: tests that a referral link and a link with an owner stay
6. RPCs ListMyShareLinks(page) and DeleteShareLink(short_code): signed-in owner only, another user's code answers NOT_FOUND, and a referral link is refused, because invites were already sent -> verify: rpc and edge tests
7. apps/buyer /account/referral: section 'Link đã chia sẻ' with target, clicks and delete with a confirm dialog -> verify: vitest

**Proof.** Red first: sharing the same product twice gives two codes today. End to end: the second share gives the same code; the owner deletes it and /s/<code> answers not found; the invite link still works.

**Depends on.** M7 (referral store); K7 only for the order of referral migrations

**Touches.** contracts/platform/sharing/v1, contexts/growth/referral/internal/{sharelink,store,rpc,app}, edge/gateway/internal/edge/sharing.go, apps/buyer referral page, e2e, openspec

**Risks.** Two logged-out visitors get the same code and so share one click count; the count of anonymous links means less. Somebody can still create many rows with invented utm values; the gateway rate limit and the 180-day job bound that. Noticed, not fixed here: the preview texts still name another brand (sharelink.go, defaultOgMeta).

**Decisions**

- The key is computed in Go, because a long utm set does not fit in a normal index.
- Logged-out sharing stays allowed; one row per target already limits the growth.

## K3. Refunds go back through the provider

Wave 10, size M, value medium. Covers no single point.

**Goal.** Every refund of an online payment, and all money that fits no order, is sent back through the provider and followed until it arrives. Today a refund is only a row in our own ledger.

**Corrections**

- Raise the audit number by one from what is on main. If the owner removes RefundPayment, only its source disappears here; returns and cancels still go through the provider.

**Final corrections**

- Raise the audit number by one from what is on main. The amount sent to the provider is money only; the condition 'applied > 0' must keep looking at money when K8d adds the xu part.

**Steps**

1. OpenSpec change provider-refunds: deltas on payment-cumulative-refunds, payment-access-control, return-refund-settlement, ui-orders, edge-route-policy and audit-query-contract -> verify: validate --strict
2. Payment migration: provider_refunds(id = our refund key, provider, provider_txn_id of the receipt, amount, status REQUESTED|SENT|SUCCEEDED|FAILED, provider_refund_ref, tries, next_try_at, last_error_code) -> verify: migration test
3. ApplyRefund (store/refund.go:198): when applied > 0 and the payment was settled from a receipt, insert the provider_refunds row in the same transaction as recordRefund. An unmatched_money row gets a provider_refunds row too, in the transaction that writes it, but no payment_refunds row and no seller entry. Under a lock on the receipt the sum of its refunds may never exceed the received amount -> verify: store tests: redelivery adds no second row; two parallel refunds of two orders in one receipt stay within the amount
4. Provider port gains Refund(id, amount) and QueryRefund(id). A worker sends due rows with growing waits and keeps the same id on every try. A timeout is resolved with QueryRefund before any new send -> verify: contract suite; test that a timeout after success refunds once
5. After 10 failed tries the row is FAILED. Admin RPCs ListProviderRefunds(status, page) and ResolveProviderRefund(id, RETRY or PAID_BY_HAND, note), scope admin, audited first as payment.refund_resolve; both in adminProcedures. PAID_BY_HAND asks QueryRefund first and is refused when the provider says it already paid -> verify: rpc tests, pinned policy test, audit count raised by one
6. apps/admin: tab 'Hoàn tiền' in the payout screen of M3 with failed and unmatched rows -> verify: vitest
7. PaymentRefund gains provider_status. apps/buyer shows 'Đang chuyển tiền về' or 'Đã chuyển tiền về' on the order -> verify: vitest
8. Mock provider: Refund writes into mock_provider_payments. A refund of an amount that ends in a documented test value fails a fixed number of times, so no extra RPC is needed -> verify: contract suite

**Proof.** Red first: a refunded online payment makes no call to a provider. End to end: a return of 40 percent is refunded, the mock provider shows one refund of that amount, and the buyer sees it as sent. A payment for an order that was cancelled meanwhile goes back in full. A failing refund appears in the admin tab and succeeds after a retry.

**Depends on.** K2; M3 (admin payout screen); M8 (audit count)

**Touches.** contracts/platform/{payment,audit}/v1, contexts/payment/payment, edge/gateway/internal/edge/{payment.go,policy.go}, apps/admin payouts screen, apps/buyer order detail, e2e, openspec

**Risks.** A refund sent twice is lost money, so the same id on every try and the query after a timeout are the core tests. Some providers refuse refunds after a number of days; then an admin pays by hand.

**Decisions**

- The seller is charged when the refund is decided, as today, not when the provider confirms it.
- A failed provider refund never undoes the order or the return.
- This package belongs to P2-Q29; the point is listed once, under K2.

## K9. Ad clicks: only a signed-in buyer costs money, once a day

Wave 10, size S, value medium. Covers C-15.

**Goal.** A rival cannot empty a campaign's budget by clicking while logged out or by clicking again and again.

**Corrections**

- Add the 2-day hashed click key to the document of C8, not to BACKLOG.md.

**Final corrections**

- The owner decided: only a signed-in buyer costs money, once a day per campaign. Add the 2-day hashed click key to the document of C8, not to BACKLOG.md.

**Steps**

1. OpenSpec change ad-click-billing: delta on promotion-ads-serving. The requirement 'A click charges the campaign's bid once and burns the budget' and its first scenario use an anonymous caller and change -> verify: validate --strict
2. promotion migration: ad_campaigns.unbilled_clicks; ad_click_days(campaign_id, day, clicker_key), primary key on all three; clicker_key is a SHA-256 of campaign id and user id, day is the Vietnam day -> verify: migration test; the test on the ad_impressions columns stays green
3. RecordClick (store/sponsored.go:270): lock the campaign as today. An empty principal: consume the token, add 1 to unbilled_clicks, charged=false. A signed-in user already present in ad_click_days for that day: the same. Otherwise insert the row and charge, in the same transaction. The seller's own click and a click on a paused or empty campaign still change nothing -> verify: red Postgres tests: 20 anonymous clicks spend 0; one buyer with 5 tokens, also in parallel, spends one bid; two buyers spend two; the overspend test stays green
4. The sweeper that purges ad_impressions (internal/consumer/sweeper.go) also deletes ad_click_days older than 2 days -> verify: purge test
5. AdCampaign.unbilled_clicks in the contract; AdCampaignTable shows 'Lượt nhấp tính phí' and 'Lượt nhấp miễn phí' -> verify: vitest
6. sponsored_click.feature: the buyer signs in for the charged click; add an anonymous click that is free. Change the unit tests that charge an anonymous click -> verify: e2e green

**Proof.** Red first: a logged-out visitor's click adds 800 to spent today. End to end: the anonymous click opens the product and costs nothing; the signed-in buyer's first click costs one bid; a second served slot on the same day costs nothing.

**Depends on.** M7 (promotion migration and outbox removal)

**Touches.** contracts/platform/promotion/v1/promotion.proto, contexts/growth/promotion/internal/{store,sponsored,consumer}, apps/seller/src/features/seller/AdCampaignTable.tsx, e2e/tests/e2e/features/ads, openspec

**Risks.** Sellers pay less than the real traffic is worth, because most visitors browse logged out. A rival with many accounts can still cause cost, one bid per account and day. The hash can be linked to a known user id, so it is personal data; it lives 2 days and goes on the DPO list.

**Decisions**

- The token and its 30 minutes stay.
- No IP address and no browser id: they need consent and are easy to change.
- The visitor always reaches the product; only the charge differs.

**Waits for.** Real invoicing of ad spend (wallet type AD_SPEND is reserved in payment.proto) is not in this point and needs a pricing decision.

## C3. Seller and admin apps run on the cluster, and the admin address is closed by default

**The apps run on the cluster since `plans/context-deploy` A9 and A14.** Still open: the admin address is closed by default. Read the steps against the code first.

Wave 11, size L, value medium. Covers X-19, S-23.

**Goal.** All three web apps run on the kind cluster over https, with links and security headers built for the cluster hosts. The admin app cannot be rendered without an address allow-list. Today seller and admin have service files, but the ApplicationSet excludes them (infra/gitops/apps/services.yaml) and they have no image tag. Links between the apps are baked at build time with localhost defaults (apps/buyer/src/domain/apps.ts:1, apps/seller/src/lib/apps.ts:1).

**Steps**

1. Change A admin-ingress-allow-list (delta for deploy-runtime). It touches the chart and values only and merges while both apps are still excluded -> verify: openspec validate --strict
2. Chart: ingress.restricted and a map ingressAllow keyed by service name, set in the environment file. ingress.yaml renders nginx.ingress.kubernetes.io/whitelist-source-range from it. A restricted service with no range, or with 0.0.0.0/0 or ::/0, fails the render with a clear message -> verify: helm template tests for missing, open and valid ranges, red first
3. services/admin.yaml: ingress.restricted true. ingressAllow.admin in envs/local.yaml and envs/e2e.yaml: loopback and the private ranges Docker uses. kind-config.yaml: listenAddress 127.0.0.1 for ports 80 and 443 -> verify: render tests for local and preview layers
4. Change B web-apps-on-cluster (deltas for deploy-runtime, local-cluster-image-wiring, frontend-cookie-secure) -> verify: openspec validate --strict
5. Red tests: NOT_DEPLOYED in test_service_layout.py becomes empty; agora-seller and agora-admin are in the images of envs/local.yaml; seller and admin render COOKIE_SECURE=true -> verify: three red tests
6. services/admin.yaml and seller.yaml: COOKIE_SECURE true and the force-ssl-redirect annotation. The buyer stays unset locally, so narrow the 'leaves it unset' cookie test to the buyer and the compose files -> verify: render tests
7. New compose overlay infra/cluster/images/web.yaml, which builds agora-buyer:cluster, agora-seller:cluster and agora-admin:cluster. All needed build args are already in the three Dockerfiles. Values: the https hosts under localtest.me for gateway, buyer and seller. New target web-images, one build at a time. Point imageSources of envs/local.yaml at them and add the overlay to COMPOSE_FILES of test_local_image_wiring.py -> verify: that test is green
8. images.sh: a release reads imageSources of its own environment file first. envs/staging/values.yaml names agora-buyer:local, so staging keeps the compose image -> verify: the dry-run test for push and release
9. Runtime origins for the login hand-off: NEXT_PUBLIC_BUYER_APP_URL in services/buyer.yaml and NEXT_PUBLIC_SELLER_APP_URL in services/seller.yaml. CORS_ORIGINS of the gateway gets the three https origins and leaves tests/local-only-keys.yaml. Delete the literal JWT_SECRET in services/buyer.yaml, which nothing in apps or packages/web reads -> verify: test_config_agreement.py and a grep
10. apps/services.yaml: remove both excludes, so ArgoCD creates the two Applications -> verify: seller and admin are Synced and Healthy
11. infra/cluster/first-admin.sh: create the random password once in a Kubernetes Secret and reuse it on later runs. Run one short-lived pod of the identity image with SEED_ADMIN_ENABLED and that Secret, then delete the pod. Do not label it app=identity, or the identity Service would send it traffic. Identity only logs a warning when the seed fails (contexts/identity/identity/internal/app/app.go:165), so the script must prove a login through the gateway. Print only the command that reads the password -> verify: the login works; check_identity_seed.py stays green; a second run changes nothing
12. smoke.sh: set SELLER_BASE_URL and ADMIN_BASE_URL. Drop the forward of the gateway to port 8080 for 'local' only; 'staging' keeps it, because its buyer image is the compose one. Tag one seller login and the admin login page as smoke for the local run only, because staging runs neither app -> verify: make smoke and make smoke-staging are green. With ingressAllow.admin set to 203.0.113.0/24 the admin host answers 403 while seller answers 200
13. Update FE-0006 open risks, the seller and admin READMEs, the gitops README, the cluster README and BACKLOG.md -> verify: docs-sync

**Proof.** Red: allow-list, layout, image and cookie tests. End to end on kind: 'Kênh Người Bán' in the buyer app opens the seller app on its cluster host already signed in. The admin signs in over https with __Host- cookies. A range that excludes the caller gives 403.

**Depends on.** W8 (which web keys are build time and which are runtime); D7; C2 (both edit services/gateway.yaml and envs/local.yaml; merge order only)

**Touches.** infra/gitops/apps/services.yaml, infra/gitops/chart, infra/gitops/services/{admin,seller,buyer,gateway}.yaml, infra/gitops/envs/{local,e2e}.yaml, infra/gitops/envs/staging/values.yaml, infra/gitops/tests, infra/cluster/{Makefile,smoke.sh,first-admin.sh,images,kind}, docs/frontend/adr/FE-0006-three-apps-on-the-platform.md, apps/{buyer,seller,admin}/README.md, e2e, openspec/specs

**Risks.** Three Next builds are slow on this machine, so they run one after the other. Docker Desktop hides the real address of a caller, so on kind the allow-list proves only the mechanism; binding the ports to 127.0.0.1 is the real local protection. The default ingress certificate is self-signed, so a person must accept it once for each host, also for the gateway host, or tracking is lost. The one-off identity pod also runs the relay and sweep workers for some seconds; check in the identity code that a second replica is safe before using it. The new port binding needs a new cluster, which has to be created anyway.

**Decisions**

- The chart refuses an admin ingress without a range. Reason: forgetting the range must stop the deployment, not open the admin app.
- The range lives in the environment file, not in services/admin.yaml. Reason: operations changes one line for each environment.
- The owner is not asked for a range now. Reason: there is no address to open, and no environment can be deployed without one. When it exists, a VPN range is the recommended value.
- Seller and admin force https. Reason: their cookies are Secure and would be dropped on http without an error.
- Staging keeps running only gateway and buyer. Reason: it exists for the canary.

**Waits for.** The real office or VPN address range from operations (S-23), a DNS name and a real certificate for each host, and an ingress that sees the true client address. The range then goes into ingressAllow.admin of that environment's file. The images must be built again with that environment's hosts.

## F9. Split the three longest files

Wave 11, size M, value low. Covers P2-AN-LONG.

**Goal.** The listing form, the environment tool and the model fake are cut into parts that can be read and changed alone, with no change in behaviour.

**Corrections**

- Merge the agora_env.py split alone, when no feature env is running. The other two splits are independent of it.

**Final corrections**

- Merge the agora_env.py split alone, when no feature env is running. The other two splits are independent of it.

**Steps**

1. Three separate PRs, pure moves, no OpenSpec delta because no behaviour changes -> verify: each PR body states that no test expectation was edited
2. apps/seller ListingForm.tsx (699 lines, one component with five sections): move the state, the validation and onSubmit to useListingForm.ts, and the sections `Thông tin cơ bản`, `Hình ảnh`, `Giá & tồn kho`, `Phân loại` and `Trạng thái` to one component each in features/listing/form/. ListingForm.tsx keeps its props and puts them together -> verify: ListingForm.test.tsx passes without an edit; type check; the seller listing e2e group; no new file is over 250 lines
3. tools/devenv/agora_env.py (1,350 lines, about 106 functions): move the code to tools/devenv/envlib/, cut along what is there: compose, ports, builds, seed, e2e, preview and state. agora_env.py stays the command with the parser and the cmd_ functions, because skills, docs/agents/project.md and docs/asdlc/ci.md call that path. REPO is computed from __file__ with parents[2] (line 24), so it needs one home with the right depth. Functions call the other modules through the module name, so a test can replace them there -> verify: `plan` prints the same text before and after for main and for one feature env; test_unit_move.py and test_agora_env.py pass with the same number of tests; one real up, e2e and down
4. For the same PR: test_agora_env.py has over 80 setattr calls on the agora_env module. After the move a patch must point at the module that holds the function -> verify: break each patched function on purpose in a scratch copy, or let agora_env.py not re-export moved names, so a wrong patch raises AttributeError instead of doing nothing
5. e2e/fakes/llm_fake/server.py (818 lines, less after F7): move the directives, the judge replies and the varied list to directives.py, judge.py and replies.py beside it. server.py keeps the handler, make_server and main. The Dockerfile copies only server.py today (line 6); copy `*.py`. Skip this PR if F7 leaves the file under 600 lines -> verify: tests in fakes/llm_fake/tests and e2e/unit/test_llm_fake.py pass without an edit; the image builds and one assistant scenario is green

**Proof.** The same tests pass before and after, with the same count. The review compares moved blocks with `git diff --color-moved`.

**Depends on.** T6 (seller upload code); F7 (removes the Langfuse half of the fake); For the form: before any package that adds a feature to it, such as photo-aware Magic Listing (P2-Q15)

**Touches.** apps/seller/src/features/listing, tools/devenv, tools/asdlc/tests/test_agora_env.py, tools/asdlc/tests/test_unit_move.py, e2e/fakes/llm_fake

**Risks.** A wrong patch target makes a test pass without testing; the step above closes that. The environment tool is used by every other package, so merge its PR while no other feature env is running.

**Decisions**

- Pure moves only. Ideas for improvement found on the way become notes, not edits.
- No re-export of moved names in agora_env.py: that is what makes stale patches fail loudly.
- The unnamed review codes of the old entry stay dropped, because no file describes them. One request id across tiers is its own point, N-03.

## K12. Save vouchers, remove old platform vouchers, and a shop name from the start

Wave 11, size M, value medium. Covers C-20, P1-47.

**Goal.** Buyers keep a public voucher in their account. An admin can clear stopped vouchers from the list. A new seller has a shop name on day one.

**Final corrections**

- Runs before K10 in promotion. No voucher kind for xu is added, so ListMyVouchers changes only for saved vouchers. Raise the audit number by one after K3.

**Steps**

1. Three OpenSpec changes that merge alone: saved-vouchers, platform-voucher-delete, first-shop-name -> verify: validate --strict for each
2. Change A: promotion migration voucher_saves(user_id, voucher_id, saved_at), primary key on both ids. RPCs SaveVoucher and UnsaveVoucher for any signed-in user, both repeatable. Only an active voucher without owner that has not ended can be saved; at most 100 per user -> verify: rpc tests for a visitor, a voucher owned by another buyer and a repeat
3. ListMyVouchers returns owned and saved vouchers, with the filters of ListByOwner (store/voucher.go:212) and a flag saved. Saving reserves no quota, and the card says so -> verify: extend the filter tests; the limit of 50 stays and owned vouchers come first
4. apps/buyer VoucherCard: 'Lưu' and 'Đã lưu'; a visitor goes to login and back. VoucherModal in the cart lists the buyer's vouchers to pick from. EraseUser deletes the saves -> verify: vitest, erasure test, and remove the comment that no backend can claim a code
5. Change B: DeleteVoucher(voucher_id), scope promotion.admin, audited first as voucher.delete. Only a platform voucher without owner that is stopped or has ended; otherwise FAILED_PRECONDITION. Without any reservation row it is really deleted and its code is free again. With one it gets archived_at and leaves List and saves, and a new reserve is refused; the stored reservation still answers a replay, because ValidateAndReserve reads the voucher by id -> verify: tests for active, ended, used and unused vouchers, a replay after archiving, and audit down
6. Change the foreign key voucher_reservations.voucher_id from ON DELETE CASCADE to RESTRICT. Lock the voucher row before looking for reservations -> verify: Postgres race test, a reserve and a delete at the same time never lose a reservation
7. apps/admin: 'Xoá' with a confirm dialog on stopped and ended rows; policy entry and audit count plus one -> verify: vitest, pinned policy test
8. Change C: SellerOnboarding asks for 'Tên shop', required, filled with 'Shop ' plus the account's display name when there is one. acceptSellerTerms ends with a redirect and the browser still holds the old token until then (features/seller/onboarding.ts), so a second call from the screen would never run. Save the name inside acceptSellerTerms with the new token, before the redirect, after validateShopName. If only the name fails, the seller still enters the centre and the getting-started card shows the step -> verify: vitest for the token used, a failure of the second call, an invalid name before becomeSeller, and an account without a display name

**Proof.** Red first: DELETE of a used voucher would silently remove its reservations through the cascade. End to end: a buyer saves a voucher, sees it in 'Voucher của bạn' and uses it; an admin stops it and deletes it, it leaves both lists and the old order still shows its discount; a new seller's shop page shows the chosen name instead of 'Shop #'.

**Depends on.** W4 and M7 (voucher package); M8 (audit count); T3 change B only for the name suggestion

**Touches.** contracts/platform/{promotion,audit}/v1, contexts/growth/promotion, edge/gateway promotion forwarder and policy, apps/buyer/src/features/voucher, apps/admin/src/features/vouchers, apps/seller/src/features/seller/{SellerOnboarding.tsx,onboarding.ts}, e2e, openspec

**Risks.** A saved voucher can run out before use; the card must not promise it. Every e2e that becomes a seller through the screen must fill in the new field.

**Decisions**

- Really delete only what was never used; archive the rest, because orders, refunds and reservations point to it.
- The shop name is asked in the form instead of set by an event: the seller sees it, and listing needs no new call to identity.
- Someone who becomes a seller only through the API keeps the label 'Shop #'.

**Waits for.** Ingress and Argo for the admin app, the other half of the old P1-47, stay under X-19.

## K4. Direct refunds are announced and correct the sales figures

Wave 11, size M, value low. Covers S-47.

**Goal.** A refund made with RefundPayment, outside a return or a cancel, reaches the order service. The order, the sales facts and the buyer's notification then show it.

**Corrections**

- Get the owner's answer before this package starts. If the call is removed, build only the removal: RPC, gateway forwarder, audit action, e2e callers, a narrow buf.yaml entry and the ADR-0009 note. The next contract package then removes that entry.

**Final corrections**

- The owner decided: keep the RefundPayment call without a button, show such refunds in the figures and tell the buyer. Drop the removal variant and its buf.yaml entry. The buyer text must be able to name money and xu apart later. It now runs before K10 and F2, so it takes the first new order migration after M8.

**Steps**

1. OpenSpec change direct-refund-event and an addendum to ADR-0009: payment.events carries a second type. Its warning about event order is outdated, because the shared outbox now claims only the oldest unpublished row of an aggregate (packages/go/pkg/outbox/claim.go:37) -> verify: validate --strict and a test that two rows of one order leave in order
2. payment.proto: event PaymentRefunded(payment_id, order_id, refund_key, source, requested_amount, amount, refunded_total, occurred_at), key order_id. ApplyRefund writes the outbox row in its own transaction for every refund with amount > 0. AggregateType stays 'Payment' and AggregateID the order id, or the order guarantee is lost. PostgresSettlementLedger therefore gets the outbox store -> verify: Postgres test, a replay writes no second row and a rollback writes none
3. order PaymentHandler (internal/events/payment.go:82) handles only source SELLER_OR_ADMIN and ignores the others, because returns and cancels already start in the order service -> verify: handler tests for each source
4. Order migration: orders.direct_refunded_amount and a table of applied refund keys. Under the order row lock add the amount once per refund_key and write the new event OrderRefundRecorded to order.events with the same item, paid_at, goods_amount and cumulative fields that M5 adds to ReturnRefunded -> verify: store test, redelivery adds nothing
5. The cumulative amount in TransitionReturn becomes returns plus direct refunds, also in its test for reversing the sold count (refunded >= goods, store/return.go). ReturnRemainder for a new return subtracts direct refunds -> verify: red test, a direct refund of 100000 and then a full return ask for more than was paid today; a second red test for the sold count
6. analytics OrderFactsFromEnvelope treats OrderRefundRecorded like ReturnRefunded (M5 step 5) -> verify: property test with mixed refunds sums to the line value
7. notification events/order.go tells the buyer that money was refunded, with the amount. The seller order view shows the refund -> verify: handler test and vitest
8. Update CONTEXT_MAP.md and the two READMEs -> verify: docs-sync

**Proof.** Red first: an admin refund of half a paid order leaves the seller revenue unchanged. End to end: the refund is made through the API; the buyer gets one notification, the revenue falls by that amount, and a later return can ask only for the rest.

**Depends on.** M5 (corrected facts); M8 (last editor of order.proto); T5; K3 only for merge order in ApplyRefund, not for function

**Touches.** contracts/platform/{payment,order}/v1, contexts/payment/payment/internal/{store,events}, contexts/ordering/order/internal/{events,store}, contexts/analytics/analytics/internal/events, contexts/messaging/notification/internal/events/order.go, apps/seller order view, docs/adr/0009, docs/architecture/CONTEXT_MAP.md, e2e, openspec

**Risks.** No screen calls RefundPayment today; only e2e support files do. Without a button this package protects figures that only an API call can damage. A full direct refund does not cancel the order, so a seller could still ship it; the seller view must show the refund. If the owner chooses to delete the call, this package becomes a small removal.

**Decisions**

- Only the order service listens. It knows the lines of the order, so analytics and notification keep one source, order.events.
- The event is written for all sources, because the backlog point asks for refunded amounts in a finance report. It costs nothing extra.

## P1. One request id and one trace from the web apps to the AI service

Wave 11, size L, value medium. Covers C-21, N-03, N-13.

**Goal.** One id from a page's log line finds the matching gateway and AI log lines, and one trace shows the gateway span and the AI span together. One search in Grafana returns the log lines of all services for that id; today somebody has to read the log of each container.

**Corrections**

- Add the test that no span or log line carries a raw user id to change B, because spans now start at the gateway edge.

**Final corrections**

- Add the test that no span or log line carries a raw user id to change B, because spans now start at the gateway edge. It runs after P2 change B, so the 'no server span for the live stream' test covers the final stream code.

**Steps**

1. Three OpenSpec changes that merge alone. Change A one-request-id (web, gateway log, AI outbound calls); change B one-trace (gateway and AI spans); change C one-log-search (compose and Grafana) -> verify: openspec validate --strict for each
2. A: the app middleware mints one id per request and overwrites any x-request-id the browser sent. It must exist before logAccess runs: today apps/buyer and apps/seller src/middleware.ts call logAccess(req) first and the session middleware builds the forwarded headers later (packages/web/session/src/middleware.ts:56-62). Mint in one helper, pass the id to logAccess, to the session middleware's forwarded headers and to deps.refresh -> verify: vitest: a browser-supplied id is replaced; two requests get two ids; the log line, the forwarded header and the refresh call hold the same id
3. A: packages/web/gateway-server/src/auth.ts:41-46 gives every RPC its own random UUID today. Read the id from next/headers in the same try/catch way as ambientClientIp (client-context.ts), and fall back to a random UUID outside a request. An explicit ctx.requestId wins, which the refresh call in the middleware needs because next/headers is not available there -> verify: vitest, red today: two RPCs of one page carry the same id; a call outside a request still has an id
4. A: add the id to logAccess in apps/buyer and apps/seller src/lib/access-log.ts. apps/admin has no access log: add the same line with only the path, never the query -> verify: vitest per app; the existing redaction tests stay green
5. A: AI outbound calls: adapters/search.py:33 and adapters/listing.py:30 use fixed metadata. Add x-request-id from get_request_id() per call -> verify: pytest with a fake channel sees the incoming id on both calls
6. B: edge/gateway: one server span per request, named by the fixed procedure or route, never the raw path. Today only the upstream client creates spans (internal/upstream/clients.go:109), so a request with two upstream calls gives two traces. Always start a new root; never adopt a traceparent from the public internet. Put the request id on the span -> verify: Go test with an in-memory exporter: one request with two upstream calls gives one trace; an inbound traceparent does not set the trace id
7. B: open no server span for /api/events/live, because it stays open for hours. StreamChat keeps a normal span that ends with the stream -> verify: test that an open live room exports no server span and that a finished StreamChat does
8. B: contexts/ai/ai interceptors/tracing.py: when telemetry is configured, extract traceparent from the call metadata, start a server span and close it in the cleanup. FastAPI is instrumented today, gRPC is not (core/telemetry_otel.py) -> verify: pytest: the span has the caller's trace id for unary and streaming calls; without OTEL_EXPORTER_OTLP_ENDPOINT nothing is imported or exported
9. B: infra/compose/services.yaml, ai: add the otel extra to UV_EXTRAS (services.yaml:554) and pass OTEL_EXPORTER_OTLP_ENDPOINT, empty by default. The AI service exports over HTTP, so it uses collector port 4318, not 4317 -> verify: the stack starts with and without the observability profile
10. B: cockpit trace list (edge/cockpit_traces.go): the root operation is now the route, not the upstream call -> verify: cockpit tests updated
11. C: a log store and a collector in the observability profile of infra/compose/infra.yaml, and a Grafana data source beside Prometheus and Jaeger. Compare Grafana Loki with the OpenSearch that already runs, by memory and setup, and write the choice into the design. Only the containers of this environment are read, the size and the age of the logs are limited, and the service name is a label while the request id is not -> verify: the stack starts with and without the profile; the data source test covers the new entry
12. C: every service writes its request id under the one name request_id, also the web access logs and the AI service -> verify: a test reads one log line of each kind
13. C: docs/runbooks/service.md: how to find one order or one request in the logs -> verify: follow the page in the end-to-end proof

**Proof.** Red first: the vitest that expects one id for two RPCs, and the pytest that expects the gateway's trace id. End to end with the observability profile: ask the assistant one question in the buyer app, take the id from the buyer log, find the gateway and AI lines with one Grafana search, and see gateway and AI spans in one Jaeger trace. Also place and pay one order: the search shows its gateway, order and payment lines, including those written by the event consumers. A log scan finds no raw user id.

**Depends on.** T7; T8; D6

**Touches.** packages/web/session, packages/web/gateway-server, apps/{buyer,seller,admin}/src/middleware.ts, apps/{buyer,seller}/src/lib/access-log.ts, edge/gateway/internal/{app,edge,upstream}, contexts/ai/ai/app/{core,transport/grpc}, contexts/ai/ai/app/modules/business/ai_assistant/adapters, infra/compose/{services,infra}.yaml, infra/observability, docs/runbooks/service.md, openspec/specs

**Risks.** Several calls of one page now share a request id. Checked: search (internal/rpc/search.go:67), the AI assistant and recommendation answers mint their own response ids, so impression joins do not change. The chat servicer of the AI service uses the incoming id (servicers/chat.py:47); check its callers. Setting the AI telemetry endpoint also turns on its GenAI metrics export.

**Decisions**

- The web server mints the id; the browser's value is not trusted.
- No browser tracing. The web apps share the id in logs only, which is what N-03 asks for.
- Use the existing OTEL settings. No new switch.
- Three changes, so the id can ship without the trace work, and the log search without either.
- The log store is local and off by default, like the rest of the profile. A real environment chooses its own, with a retention period that the DPO accepts.

## C4. On the cluster the gateway sees the buyer's address, not a pod's

Wave 12, size S, value medium. Covers S-24.

**Goal.** Login history, the session list and the limits for logged-out visitors use the address of the real caller. Today TRUSTED_PROXIES is the Service name buyer (infra/gitops/services/gateway.yaml). The gateway resolves the name and compares it with the socket peer (edge/gateway/internal/edge/clientctx.go, Refresh and Contains). The name gives the Service address, while the peer is a pod address. The web server already forwards the visitor's address on every call (packages/web/gateway-server/src/auth.ts:34), so only the trust is missing. The direct api host has the same problem: the peer there is the ingress controller, so all visitors would share one limit.

**Steps**

1. OpenSpec change cluster-client-address (deltas for deploy-runtime and gateway-service-runtime) -> verify: openspec validate --strict
2. New infra/cluster/client-address-check.sh: from a pod with a known address, call register, login and ListSessions through the ingress controller with Host api.localtest.me and a forged X-Forwarded-For. Then log in through the web page from the same pod and compare the session address with the pod address -> verify: red today, both show an address of the proxy
3. Chart: value service.podsAlias renders a second Service <name>-pods with clusterIP None and publishNotReadyAddresses true, so its name resolves to all pod addresses. Turn it on for buyer, seller and admin -> verify: render test; every other service renders byte-identical
4. platform/ingress-nginx: add a headless Service controller-pods in namespace ingress-nginx that selects the controller pods, and list it in kustomization.yaml -> verify: manifest test on the selector
5. services/gateway.yaml: TRUSTED_PROXIES "buyer-pods,seller-pods,admin-pods,controller-pods.ingress-nginx", and correct the comment above it -> verify: a test that every name is a headless Service of the manifests. Go code does not change, because the parser accepts dotted names and several addresses, and a name that does not resolve trusts nobody
6. Run the check on kind, delete the buyer pod and repeat the check until it passes, for at most 120 seconds. The gateway resolves every 30 seconds (edge/gateway/internal/app/run.go:151) and the cluster DNS caches on top of that -> verify: it passes in that time; the forged header never appears
7. Two pods with different addresses send tracking beacons above the limit of one visitor -> verify: only the noisy pod gets 429
8. Correct ADR-0003, the three web READMEs and FE-0006, and remove S-24 from BACKLOG.md and from the first-deploy checklist -> verify: docs-sync

**Proof.** The check script is red before and green after the change, on the direct path, on the web path and after a pod restart. It prints pass or fail only, never a user id.

**Depends on.** C3 (seller and admin run on the cluster, and both edit services/gateway.yaml)

**Touches.** infra/gitops/chart, infra/gitops/services/{buyer,seller,admin,gateway}.yaml, infra/gitops/platform/ingress-nginx, infra/gitops/tests, infra/cluster/Makefile, infra/cluster/client-address-check.sh, docs/adr/0003-auth-model.md, openspec/specs/deploy-runtime, openspec/specs/gateway-service-runtime

**Risks.** A new web pod is untrusted until DNS and the gateway have refreshed, about one minute at worst, and its visitors share one limit for that time. This fails on the safe side. On kind every browser on the laptop shows the Docker gateway address, so two real clients can be told apart only from pods.

**Decisions**

- Headless Services and not the pod address range. Reason: the range would let any pod write the address of a user into the login history.
- The ingress controller is trusted too. Reason: nginx overwrites X-Forwarded-For by default and the ConfigMap does not change that. Without this trust all direct calls share one address.

**Waits for.** A real environment with a load balancer in front of the ingress. Its address or PROXY protocol setting must be configured in the controller, and TRUSTED_PROXY_HOPS of the web apps checked. Run the check script there.

## F2. Warehouse looks up a batch once, not once per event

Wave 12, size S, value low. Covers P2-AN-HARDEN.

**Goal.** Writing a batch of tracking events scans the warehouse table once, not once per event.

**Final corrections**

- Runs in wave 12, after K4. Change WriteOrderFacts in the form that M5 and K4 leave. If its benchmark shows no problem, it ends as a deleted backlog line.

**Steps**

1. Measure first, before any spec work. Go benchmark in internal/warehouse/duckdb: Writer.Write with batches of 500 on a table of 0, 100,000 and 1,000,000 rows. buildIdempotentInsert (duckdb.go:61-70) runs `NOT EXISTS (... WHERE event_id = ?)` for every row (tracking_events.go:78-126), and the code creates no index on event_id, so the cost should grow with the table -> verify: the numbers are in the PR body. If a batch of 500 on 1,000,000 rows takes under 200 ms (a tenth of the 2 s flush interval), stop: delete the BACKLOG line and record the number
2. If it is slower: OpenSpec change `warehouse-bulk-append`, delta for analytics-service-runtime; the idempotency and erasure rules do not change -> verify: openspec validate --strict
3. Pin today's behaviour with tests before the change: a duplicate inside a batch, a duplicate against the table, a late event of an erased user, a failure in the middle of a batch, and the duplicates_skipped counter -> verify: green on the old code
4. Writer.Write, inside the same transaction: one query `SELECT event_id ... WHERE event_id IN (batch ids)`, drop those and repeated ids in Go (the first one wins), then insert the rest with a prepared plain INSERT. Tombstone lookup and pseudonym mapping stay as they are. The duplicate count is batch size minus rows kept -> verify: the pinned tests stay green and the benchmark at 1,000,000 rows is at least 5 times faster
5. Only if the row inserts themselves are now the slow part in the benchmark, use multi-row VALUES. Do not add a temporary table or the driver's Appender without that number -> verify: benchmark in the PR body
6. Use the same lookup for WriteOrderFacts (facts.go:78-134) in the form M5 leaves it. Leave WriteEngagementFacts and UpsertListingSellers alone: engagement handles one record at a time and the seller map has a primary key -> verify: analytics suite
7. Correct the comments and README lines that describe the insert -> verify: internal/docs tests

**Proof.** The benchmark before and after, on the same machine, is the proof. The behaviour tests are green before and after. Once on a feature env: one tracking and one order scenario; the seller report and the Parquet export show the same rows.

**Depends on.** T5 (removes the BigQuery driver, adds the purge to the same writer); M5 (changes the order facts)

**Touches.** contexts/analytics/analytics/internal/warehouse/duckdb, contexts/analytics/analytics/README.md, openspec/specs/analytics-service-runtime

**Risks.** Lookup then insert is safe only while one consumer writes each table. That is true today: the main batch handler is the only caller of Write and WriteOrderFacts (events/handlers.go:99-104), and DuckDB allows one writing process. State this in the README, because a second writer would need the per-row check again.

**Decisions**

- Stop after the measurement if the gain is not needed. This is the only point here whose value is not shown by reading the code.
- One lookup plus plain inserts instead of a temporary table: the repeated scan is the suspected cost, and this needs no connection-bound table and no cleanup.
- No unique index on event_id: the code says old volumes may hold duplicates (duckdb.go:54-60), and one lookup per batch is enough.
- The other parts of the old hardening group have their own packages (T3, T6) or cluster points.

**Waits for.** Tuning BATCH_MAX_SIZE and the flush interval needs real event volume.

## K10. A flash sale can limit units per buyer

Wave 12, size M, value medium. Covers P1-34.

**Goal.** An admin or seller can set how many units one buyer gets at the sale price. More units are refused with a clear text.

**Final corrections**

- Runs in wave 12, after K9 and K12 in promotion and after K4 in order. Take the next migration numbers at that time.

**Steps**

1. OpenSpec change flash-sale-buyer-limit: deltas on flash-stock-contract (closed reason set), flash-stock-hold, flash-sale-admin, order-advertised-price, promotion-user-erasure and seller-marketing-hub -> verify: validate --strict
2. contracts: FlashSaleCampaign.per_buyer_limit (0 = no limit) in create and update; ReserveFlashSaleStockRequest.buyer_id; new refusal reason buyer_limit; optional buyer_remaining in GetActiveFlashSaleResponse -> verify: contract tests, pinned reason list
3. promotion migration: flash_sale_campaigns.per_buyer_limit and flash_sale_holds.buyer_id with index (campaign_id, buyer_id) -> verify: migration test
4. Reserve (store/flashsale_hold.go) counts the buyer's committed units and live holds under the campaign lock it already takes, after the replay check and before the stock check. A campaign with a limit refuses an empty buyer_id -> verify: red Postgres test: limit 2, ten parallel reserves of 1 by one buyer give 2; a release or cancel gives units back; a replay is unchanged
5. GetActiveFlashSale reads the buyer from the signed-in user principal, which the gateway and the order service already forward (order internal/upstream/promotion.go:68-69), not from a request field. With the allowance used up it answers active=false, so product page, cart and checkout use the normal price and the buyer can still buy. A visitor sees the public limit -> verify: rpc tests for a visitor, a buyer with units left and a buyer without; a test that the order service forwards the user on this call
6. order: send buyer_id only in ReserveFlashSaleStock (order/flashprice.go holdFlashLine). precheckPrices adds up all cart lines of one campaign, variants included; more than buyer_remaining gives ErrFlashBuyerLimit with reason FLASH_BUYER_LIMIT and the allowed number, before anything is held. holdFlashLine maps buyer_limit to the same error and does not change the price -> verify: order tests with two variants of one listing and with a race
7. apps: a field in the admin CreateCampaignForm and the seller FlashSaleForm; the product page shows 'Tối đa N sản phẩm mỗi người'; the checkout refusal asks to lower the quantity -> verify: vitest
8. EraseUser blanks buyer_id in holds -> verify: erasure test

**Proof.** Red first: one buyer takes all 10 units today. End to end: limit 2; buying 3 is refused with the text, buying 2 works, the next checkout shows the normal price, and cancelling the first order opens the sale price again.

**Depends on.** M7 (flash sale create loses its event); M8 (order service order)

**Touches.** contracts/platform/promotion/v1/promotion.proto, contexts/growth/promotion/internal/{flashsale,store,rpc}, contexts/ordering/order/internal/{order,rpc}, apps/admin campaigns, apps/seller marketing, apps/buyer product and checkout, e2e, openspec

**Risks.** A buyer with several accounts avoids the limit. The hold table then contains a buyer id, so erasure must cover it. After a crashed checkout the buyer's own hold counts until it expires.

**Decisions**

- Default 0: today's campaigns do not change.
- The limit counts units, not orders.
- The buyer comes from the principal: nobody can ask what another buyer has bought, and the order service needs no new service call.

## K7. Referral rewards: fraud check, admin review and notifications

Wave 12, size L, value medium. Covers P1-42.

**Goal.** A suspicious referral reward waits for an admin instead of being released. The inviter hears about each reward. This must exist before xu are worth money.

**Corrections**

- Add the allowFrom entry for referral to audit to the exact caller lists of C2. The new consumer of referral.events must ignore ReferralAttributed and ReferralRejected. Update the 'One side is missing' text in CONTEXT_MAP.md.

**Final corrections**

- Runs in wave 12, before K8a. Take the referral migration number after K13. Add referral to the callers of audit in the exact allowFrom lists of C2. The new consumer ignores ReferralAttributed and ReferralRejected. ReferralRewardReleased has its first consumer now, so update CONTEXT_MAP.md; K8a adds the second. Signal (d) compares the money paid, so total_amount must stay the money part.

**Steps**

1. OpenSpec change referral-review: deltas on referral-service, referral-user-erasure, edge-route-policy, audit-query-contract, buyer-notifications and frontend-referral-invite -> verify: validate --strict
2. contracts: ReferralRewardStatus gains HELD; RPCs ListHeldRewards(status, page) and ResolveHeldReward(id, RELEASE or VOID, note); audit action referral.reward_resolve -> verify: contract tests, audit count raised by one
3. referral migration: referral_rewards gains seller_id, order_total, signals TEXT[], resolution, resolved_by, resolved_at, note; the status check gains HELD. ApplyOrderCompleted copies seller_id and total_amount, which OrderCompleted already carries (order.proto:711-721) -> verify: migration and consumer tests
4. Four signals, computed in releaseOne (store/attribution_pg.go:310) under the referrer lock: (a) the first order was bought in the inviter's own shop; (b) at least 3 invited first orders, and more than half, in the same shop; (c) at least 5 invited accounts registered within 24 hours; (d) the order cost less than the reward. Any one makes the reward HELD instead of RELEASED -> verify: table test per signal at and below its limit; two parallel sweeps give one state
5. The limits of (b) and (c) are settings with checks at start, next to REFERRAL_DAILY_CAP. HELD rewards count for the lifetime cap (countLive already counts everything except VOID) -> verify: config and cap tests
6. ApplyReturnRequested voids a reward only when it is PENDING (attribution_pg.go:244-247). It must void a HELD one too -> verify: red test, a return on the order of a held reward ends it
7. ResolveHeldReward: scope admin, audited first and refused when audit is down, compare-and-set from HELD. RELEASE writes the resolution and sets the reward back to PENDING; the normal sweep then releases it under the daily and lifetime caps and skips the signals because a resolution exists. VOID ends it, and the referral does not go back to ATTRIBUTED, or the next order would earn the reward again -> verify: rpc tests for a buyer, an admin, a second resolve, a full daily cap, a later order after VOID, and audit down; policy pin test
8. referral gets auditx, UPSTREAM_AUDIT_ADDR in compose and Helm, an audit network policy entry, and the call in units.yaml and the context map -> verify: units and GitOps tests
9. apps/admin: a tab 'Thưởng giới thiệu' in the cases screen, beside the cash-on-delivery tab of M8: inviter, invited account, order, shop, signals in words, and links to both users, where the existing status action applies a penalty -> verify: vitest
10. notification: new consumer of referral.events (own group and DLQ topic in topics.txt and redpanda.yaml). ReferralRewardReleased tells the inviter the amount and links to /account/referral. HELD sends nothing; the buyer page shows 'Đang xem xét' without the reason -> verify: handler test with a redelivery; topic comparison test
11. EraseUser voids only PENDING rewards today (store/postgres.go:183): a HELD reward of an erased inviter becomes VOID too; seller_id is cleared when that seller is erased -> verify: erasure tests

**Proof.** Red first: a seller invites a buyer, the buyer's first order is in that seller's shop, and the reward is released today. End to end with the referral overlay: that reward becomes HELD, an admin voids it and the audit log has the entry; a normal invite is released and gives one notification.

**Depends on.** M8 (cases tab pattern and audit count); M7 (same store file); D6 and D7 (redpanda.yaml, last editors)

**Touches.** contracts/platform/{referral,audit}/v1, contexts/growth/referral, contexts/messaging/notification, edge/gateway policy and referral forwarder, apps/admin cases screen, apps/buyer referral page, infra/compose, infra/gitops, units.yaml, docs/architecture/CONTEXT_MAP.md, e2e, openspec

**Risks.** Honest groups, such as a family buying in one shop, can be held. That costs them time, not the reward. The limits are guesses without data. Accounts that share an address or a device are not seen.

**Decisions**

- Nothing is penalised automatically, the same rule the owner set for M8.
- The check runs at release, not at sign-up: by then the order and the group around it are known.
- A signal on unconfirmed cash-on-delivery orders is left out: many honest buyers never confirm, and signals (a), (b) and (d) already catch cheap or arranged orders.
- The flags stay in the referral service. M8 judges sellers and this judges rewards; they share only the admin screen.
- Login throttling is not here; T3 covers it.

**Waits for.** Signals from a shared IP address, device, phone or delivery address need the DPO's answer first, because referral would receive new personal data. They would come as a yes/no answer from identity or order, never as raw values.

## P4. Seller replies and a check on review text

Wave 12, size M, value low. Covers P1-13, Owner decision 6.

**Goal.** A seller can answer a review once, and contact details cannot be posted in a review or a reply. Reviews cannot be edited after posting.

**Corrections**

- Add infra/gitops/platform/featurestore to the touched files, because its new versions replace those of P3.

**Final corrections**

- Reduced by the owner: seller replies and the text check only, size M. It no longer touches analytics, feature store, recsys, ai or the GitOps feature store. Reviews cannot be edited. It must merge before K8a, which edits the same contract and unit.

**Steps**

1. Two OpenSpec changes that merge one after the other: review-text-check and review-seller-reply. The first one also states the rule that a posted review cannot be edited -> verify: openspec validate --strict for each
2. Text check in engagement, one function used by CreateReview (internal/rpc/reviews.go:18-45, no check today) and ReplyToReview. It refuses Vietnamese phone numbers, links, email addresses and the words of one short list kept in the repo. Words match whole and with their accents. The error is INVALID_ARGUMENT with a stable reason -> verify: table test with prices, sizes and order numbers that must pass, and spaced or dotted phone numbers that must fail; the refused text is never logged
3. ReviewModal.tsx shows a clear Vietnamese message for that reason and says before sending that a review cannot be changed later -> verify: vitest
4. Seller reply: table review_replies(review_id PK, seller_id, body, created_at), RPC ReplyToReview with at most 500 characters, and an optional reply on the Review message. The caller must be the seller stored on the review. A second reply gives ALREADY_EXISTS. A hidden review refuses a reply and hides an existing one; an unhide (P3) shows it again -> verify: Postgres and rpc tests: another seller gets PERMISSION_DENIED; a review without a seller_id is refused; 501 characters are refused; two parallel replies store one
5. Erasure: Erase (internal/store/erase_pg.go:20-45) also deletes the replies of an erased seller. Reviews stay anonymised as today -> verify: extend the erasure Postgres test
6. Gateway forwarder for ReplyToReview, signed-in users only -> verify: edge test
7. Screens: a reviews page per listing in apps/seller with a reply form, and the reply under the review in the buyer ReviewList -> verify: page and component tests

**Proof.** Red first: a review with a phone number is accepted today. End to end: a buyer reviews a completed order, the seller replies, and the product page shows the reply. A reply with a phone number and a second reply are refused, and no screen or call can change the review.

**Depends on.** W5 (review moderation); P3 (merge order in the review store and contract, and the unhide case)

**Touches.** contracts/platform/engagement/v1, contexts/community/engagement, edge/gateway/internal/edge, apps/buyer/src/features/review, apps/seller/src/{app/seller,features}, e2e, openspec/specs

**Risks.** A word list gives false refusals; keep it short and match whole words. A buyer with a typo or a changed opinion cannot correct the review. Product questions and answers do not get this check here.

**Decisions**

- Refuse at once with a reason. No approval queue, because nobody would work through it.
- One final reply per review, under the same rule as the review itself: no edit after posting. Chat exists for a conversation.
- No rating can change, so no ReviewEdited event, no analytics fact and no new feature-store version are needed.
- Nobody is notified about a reply yet: notification does not read engagement.events today.
- Existing reviews are not checked again.

## P5. Magic Listing takes the price from comparable listings

Wave 12, size M, value medium. Covers P2-Q15.

**Goal.** The suggested price comes from real similar products on the marketplace. When there are too few, the screen says so instead of inventing a price.

**Corrections**

- Remove CONTEXT_MAP.md from the touched files; both calls are listed. Start after the F9 split of ListingForm.tsx.

**Final corrections**

- Remove CONTEXT_MAP.md from the touched files; both calls are listed. Start after the split of ListingForm.tsx in F9.

**Steps**

1. OpenSpec change magic-listing-comparable-price: deltas for the AI specs that name Magic Listing and for ui-seller -> verify: openspec validate --strict
2. contracts/platform/ai/v1/ai.proto: add comparable_count to MagicListingResponse; price 0 and 0 means no suggestion -> verify: buf lint and generation
3. Correct the category ids of the rules. They return cat-home-living and cat-general (ai_assistant/listing.py), which the listing service does not have (0001_init.up.sql:129-137 has cat-home). Map to cat-home, and return an empty id when nothing matches -> verify: red pytest: every returned id is in the seeded category list or empty
4. ai adapters: extend GrpcListingSearch with a lexical search without the in_stock filter and with an optional category, and carry seller_id, which SearchHit already has. Add a batch read of listings over BatchGetListings from W6, because a search hit has no price -> verify: adapter tests with a fake channel
5. ListingCopywriter.generate becomes async and receives both ports and the id of the calling seller. Take up to 40 published hits for the title hint in the chosen category, leave out the caller's own listings, keep at most 2 per seller, and need at least 5 prices. Suggest the 25th to 75th percentile, rounded to 1,000 VND -> verify: pytest table: 4 prices, 5 prices, one extreme price, one seller with 20 listings, only own listings
6. Delete _estimate_price_range, which returns fixed numbers for words such as 'tai nghe'. Search or listing being down gives no price but still returns title and description within a fixed time limit -> verify: pytest with a failing and a slow search
7. Change model_version from rules-v1 to rules-v2 for this RPC, so accept rates of both can be compared -> verify: provenance tests
8. apps/seller MagicListingAssist.tsx: show 'Dựa trên N sản phẩm tương tự', or 'Chưa đủ sản phẩm tương tự để gợi ý giá' without an apply button -> verify: vitest for both
9. Update the golden fixture and e2e magic_listing.feature, which expect a price today -> verify: both green

**Proof.** Red first: a title with 'tai nghe' returns 250,000 to 490,000 with an empty catalogue today; the test expects no price. End to end: create six similar listings from three sellers through the API, wait for the index, ask as a fourth seller, and see a range inside their prices and the count 6. For a title with no similar product, the screen shows no price.

**Depends on.** W6; W7; T7; T8

**Touches.** contracts/platform/ai/v1/ai.proto, contexts/ai/ai/app/modules/business/ai_assistant, contexts/ai/ai/app/bootstrap, contexts/ai/ai/app/transport/grpc/servicers/ai.py, apps/seller/src/{features/listing,lib/gateway/ai.ts}, docs/architecture/CONTEXT_MAP.md, e2e/tests/e2e/features/{ai,seller}, openspec/specs

**Risks.** A word match can compare a phone case with a phone. The category filter and the percentiles reduce this but do not remove it.

**Decisions**

- Advertised prices, not sold prices: the catalogue has them and the seller can check them.
- The caller's own listings do not count, so an edited listing never confirms its own price.
- No model is needed for this part, so it does not wait for one.
- Lexical search only. The local embedding model is a stand-in, so semantic matches would mean nothing.

## C5. KYC documents and product images can be uploaded on the cluster

**Built by `plans/context-deploy/full-cluster-e2e.md`, A12 and A13, on 2026-12-26.** Still open: a KMS key with a backup, and a storage user for each service.

Wave 13, size M, value medium. Covers X-18.

**Goal.** A seller can upload identity documents and product images on the cluster, and an admin can open the documents. Today MinIO there has no kyc-documents bucket and no encryption key (infra/gitops/platform/infra/minio.yaml). The upload address is minio:9000, which a browser cannot reach (services/verification.yaml). Product images fail as well: services/listing.yaml sets no STORAGE_* value, so the code signs for localhost:9000 (contexts/catalog/listing/internal/config/config.go:15-21).

**Steps**

1. OpenSpec change cluster-object-storage (deltas for deploy-runtime, kyc-documents, listing-image-upload) -> verify: openspec validate --strict
2. Red tests: the MinIO init job of the cluster creates every bucket that compose creates for deployed units, with the same access and encryption commands; no KMS key literal is in infra/gitops; listing and verification sign for a host that has an ingress -> verify: red on the first and the third; the second guards the change
3. minio.yaml: an init container (the minio-client image, which has a shell) writes a random 32-byte key once to its own emptyDir. MinIO reads it through MINIO_KMS_SECRET_KEY_FILE. First check that the pinned image supports the variable; if not, seed the key through Vault -> verify: the pod is ready and mc encrypt set sse-s3 succeeds
4. minio-init job: add kyc-documents with anonymous access none and sse-s3 encryption, as kyc-minio-init does in infra/compose/services.yaml. Let the job fail when one command fails -> verify: an anonymous GET of a stored document gives 403, and a HEAD shows server-side encryption
5. Ingress s3.localtest.me to port 9000 of MinIO, only for the paths /listing-images and /kyc-documents. The console, the MLflow bucket and the backup bucket get no address. Body limit 11 MB. Keep it in a separate platform folder, so the preview environments do not claim the same host -> verify: manifest test; a request for /mlflow-artifacts gives 404 from nginx; the preview tests stay green
6. services/verification.yaml: STORAGE_PUBLIC_ENDPOINT https://s3.localtest.me, and remove the key from tests/local-only-keys.yaml. services/listing.yaml: STORAGE_ENDPOINT s3.localtest.me, STORAGE_USE_SSL true, STORAGE_PUBLIC_BASE_URL https://s3.localtest.me/listing-images. The listing service only signs and never connects to storage (internal/objects/storage.go), so a public name is safe there. Update the verification golden file if its render changes -> verify: test_config_agreement.py and test_chart_render.py
7. infra/cluster/images/web.yaml: NEXT_PUBLIC_MEDIA_BASE_URL for buyer and seller, because the browser security header allows only this origin (packages/web/config/src/next.mjs) -> verify: the header of the seller page on the cluster names the s3 host
8. New target smoke-kyc: use the admin of first-admin.sh and run the upload, submit, review and approve scenario of the KYC e2e group plus one image upload. The browser uploads through the ingress. Only the bucket checks use a port-forward of MinIO (KYC_S3_ENDPOINT). Scenarios that call docker are left out -> verify: green on kind
9. Update the known gaps, the first-deploy checklist and BACKLOG.md -> verify: docs-sync

**Proof.** End to end in the browser on kind: a seller uploads a document and submits, the admin opens it and approves, and the payout gate opens. The seller publishes a listing with an image and the buyer sees it. An anonymous request for the document is refused.

**Depends on.** C3 (cluster web images, first admin, ports bound to the laptop only); T6 (upload size and the pinned document check use the same calls)

**Touches.** infra/gitops/platform/infra/minio.yaml, infra/gitops/platform (new ingress folder), infra/gitops/apps, infra/gitops/services/{verification,listing}.yaml, infra/gitops/tests, infra/cluster/images/web.yaml, infra/cluster/Makefile, openspec/specs/deploy-runtime, openspec/specs/kyc-documents, openspec/specs/listing-image-upload

**Risks.** The key and the data live in the same pod and disappear together. That is right for test data and wrong for real data. After a MinIO pod restart the buckets are gone until the next ArgoCD sync runs the init job; this is so for listing-images today. MinIO still uses its development login, so the ingress must never be reachable from outside the laptop. T6 compares ETags under encryption, so run its check here too. A person must accept the self-signed certificate of s3.localtest.me once, or uploads fail without a clear message. The support of the key file variable is from memory and must be tested first.

**Decisions**

- The key is generated in the pod, not seeded by Vault. Reason: no secret in the repo, preview environments have no Vault, and the data does not outlive the pod.
- Product images are fixed in the same change. Reason: they need the same public storage address, and a seller cannot test the cluster without them.
- Only two bucket paths are public. Reason: the same MinIO holds model files and database backups.

**Waits for.** A real environment: persistent storage, a KMS key from Vault or a cloud KMS with a backup, and storage users for each service instead of the root user. The code already refuses minioadmin in staging and prod (contexts/identity/verification/internal/config/config.go, listing config.go). Real documents also wait for the DPO answer on retention.

## F3. Parked outbox rows: an alert and a requeue command

Wave 13, size M, value medium. Covers S-09.

**Goal.** When an event can never be sent, an operator can see it and its cause, and puts it back with one command after fixing the cause.

**Final corrections**

- Runs in wave 13, when compose is free. The list of services with an outbox is read from the code at that time; engagement still has one after K8a.

**Steps**

1. Two OpenSpec changes and two PRs: `outbox-requeue-command` (go-platform-sdk) and `outbox-parked-alert` (observability). The command is useful alone -> verify: openspec validate --strict
2. SDK: add a read-only Store.ListParked(ctx, filter, limit) that returns event id, topic, event type, attempts, error and created_at, without payload and aggregate id. Stats (outbox/store.go) gives only counts, so today an operator cannot see what a filter would match -> verify: red test on a real Postgres: only failed rows that match the filter, oldest first
3. New command packages/go/cmd/outbox-requeue, shaped like cmd/dlq-redrive: config.Load with the SDK Postgres group (DATABASE_URL); flags -table (required), and exactly one of -event-id, -topic, -error-contains or -all. Without -apply it prints the matching parked rows and their number. With -apply it calls Store.Requeue or Store.RequeueParked. Output is JSON -> verify: red test on a real Postgres: a parked row stays parked without -apply and is pending with it; a published row is never changed; no selector or two selectors exit with 2; the output holds no payload and no aggregate id
4. The gauge outbox.rows is registered by the relayer (outbox/relayer.go:152), but nobody exports it: in compose only the gateway gets OTEL_ENABLED (infra/compose/services.yaml:526). Give the services that still have an outbox after M7 the same settings: identity, payment, listing, referral, order, engagement, chat. Keep the default `${OTEL_ENABLED:-false}` -> verify: a test lists every unit whose app calls outbox.NewStore and fails when its compose entry has no OTEL settings; red today
5. GitOps: add the settings where the gateway has them, in the staging-on-kind values, for the seven services if such an entry exists; otherwise record them as local-only in infra/gitops/tests/local-only-keys.yaml with a reason and add one line to the first-deploy checklist -> verify: test_config_agreement.py
6. Put the Prometheus rules in infra/observability/prometheus/rules/alerts.yml, mount the folder in the compose Prometheus and name it under rule_files. The compose Prometheus loads no rules today. The GitOps ConfigMap prometheus-rules keeps a copy, because the platform manifests are plain files -> verify: a test compares both copies and is red when one changes; `promtool check rules` passes; the promtool cases in e2e/scripts/tests/test_gitops_ga4.py stay green
7. Alert OutboxRowsParked: the maximum of the parked gauge per service above 0 for 5 minutes, severity warning. Read the metric and label names from one real scrape, because the collector adds the prefix `marketplace` and turns the service name into a label -> verify: promtool unit test: 1 parked row fires after 5 minutes, 0 does not, two replicas give one alert
8. docs/runbooks/alerts.md: a table row and a section: list the parked rows, read the error, fix the cause, dry run, apply, check that the gauge is back at 0. Give the table name per unit. packages/go/README.md names the command. Replace the hand-written SQL in the identity README (line 122) and the open note in the chat README (line 167), and correct the lines in the listing and chat READMEs that still say a row is parked after OUTBOX_MAX_ATTEMPTS; since SDK v1 only a permanent record error parks -> verify: README tests of these units, docs-sync

**Proof.** Red first: the command test, the settings test and the promtool test. Once by hand on a throwaway feature env with the observability profile and OTEL_ENABLED=true: lower max.message.bytes of listing.events with rpk, create a listing through the API so its row is parked, see OutboxRowsParked fire in Prometheus, restore the limit, run the command with -apply, and see the listing in search and the alert resolved.

**Depends on.** M7 (removes the promotion outbox); D6 (compose); D7 (GitOps, runbooks and first-deploy checklist)

**Touches.** packages/go/pkg/outbox, packages/go/cmd/outbox-requeue, packages/go/README.md, infra/compose/services.yaml, infra/compose/infra.yaml, infra/observability/prometheus, infra/gitops/platform/monitoring/alerts.yaml, infra/gitops/envs/staging, infra/gitops/tests, docs/runbooks/alerts.md, docs/asdlc/release.md, contexts/{messaging/chat,identity/identity,catalog/listing}/README.md, openspec/specs/go-platform-sdk, openspec/specs/observability

**Risks.** Turning on OTEL also sends traces, so the local collector and Jaeger use more memory; the default stays off locally, and then no alert can fire. The relayer still logs an ERROR when it parks a row. A parked row blocks every later event of the same item, and a requeue without fixing the cause parks it again.

**Decisions**

- Dry run is the default and shows the matched rows, because the command changes a service's table.
- The command runs from the repository with `go run`, like dlq-redrive. On a cluster it goes through a port-forward to Postgres.
- No admin screen and no automatic requeue: only a permanent record error parks a row, so it is rare and needs a human look.
- The table name is a flag, not a list in the SDK, so the shared package knows no service.
- OTEL_ENABLED is an existing setting of the shared config; no new flag is added.

**Waits for.** Delivery to a person needs a shared environment and a real receiver (mail or chat) in Alertmanager. Today the only route is the webhook-logger.

## V4. Load test: data stays correct when buyers compete

After A5 of the deploy platform plan and by wave 12, size L, value high. Covers N-23.

**Goal.** One command puts many buyers on the same item through the gateway and then proves that orders, stock, payments and vouchers agree. Each service has tests for its own races (more than 60), but only one e2e scenario sends two requests at the same time, so races between services are open. It is a shared frame like `e2e/`, to which a context adds a scenario.

**Steps**

1. Choose the tool with a half-day trial on the first scenario. Needs: Connect/JSON calls to the gateway, sign-in per virtual user, a fixed number of requests at the same moment, an exit code. First candidate: k6 -> verify: the choice and its reasons in an ADR draft for the owner
2. Folder `load/` with the shared frame: accounts, listings and vouchers made through the API, sign-in, the two levels, the report. Light: a few dozen users go through the flow once. Contention: all of them want the same item -> verify: the light level passes on a feature env
3. Wait until the system is quiet before any check: no unsent outbox row and no consumer lag, with a time limit. Reaching the limit is a failure with its own message -> verify: a stopped consumer gives that message, not "lost event"
4. Checks after the load, through the API where it can answer. Read-only database queries only for what it cannot -> verify: a planted wrong row turns each check red
5. Scenarios, one at a time:
   - (1) many buyers check out an item with little stock: units sold equal the stock at most, and each accepted order has its stock and its payment
   - (2) a flash sale with a voucher: neither the sale limit nor the quota is passed, and refused buyers keep their voucher
   - (3) payment, cancel and expiry of the same order at once: one ending, and money and stock match it
   - (4) the same payment request many times: one payment, one entry in the seller's ledger
   -> verify: each passes three times in a row on clean data
6. A Make target, load/README.md (how to add a scenario), and the row in section 7a -> verify: a second person or agent adds a scenario from the README alone

**Proof.** In a scratch branch, remove one guard between services (for example the idempotency key of the reservation): the matching scenario turns red. Restore it: green three times in a row.

**Depends on.** A5 of plans/context-deploy (its stop with the measured memory); K10 changes scenario 2 if it lands first

**Touches.** load/ (new), Makefile, docs/adr, docs/asdlc, docs/agents/project.md. Services only where a scenario finds a defect

**Risks.** The laptop is the limit (Docker has 12.6 GB): run it alone, without staging or e2e. A timeout under load is not a wrong result, so the checks compare states, not answers. The rate limit of the gateway can hide the race: read the limits of the env first.

**Decisions**

- Correct data, not capacity. Latency is written to the report and never decides the result. Reason: numbers from a laptop vary with the machine.
- Only flows across services. Reason: single-service races are tested already.
- Not in the gate of a PR. It runs on request, after the full e2e, when a change touches one of the flows.
- Later, with a stronger environment: long runs, load until failure, comparison of latency between runs, Grafana.

## K16. Addresses use administrative units, not free text

Right after the PR of the missing test types, size L, value high. Covers N-25.

**Goal.** A delivery address names a real province and ward by code. Today `city`, `district` and `ward` are free text, and the shipping fee looks for letters in the city: order/internal/order/checkout.go, isMajorCity, accepts "Hồ Chí Minh", "HCM", "Hà Nội" and "HN". A buyer who types "Ha Noi" or "Sài Gòn" pays 35,000 instead of 20,000 and gets 4 days instead of 2.

**Owner decisions, 2026-12-24**

- The province is an enum. Buyers can enter an address with the units of today and with the old ones.
- The ward is chosen from a list, not typed.

**How "both" is read** (to be confirmed with the design): the codes of today are the only stored truth. Today there are 34 provinces and 3,321 wards without districts (Decision 19/2025/QĐ-TTg, in force since 2025-07-01). The form has a second tab with the old units (63 provinces, districts, wards), which finds the unit of today.

**Steps**

1. OpenSpec change address-administrative-units: deltas on order-address-eta, advertised-price-ui, checkout-contract, identity-auth-contract and the address parts of ui-account -> verify: openspec validate --strict
2. Data: contracts/admin-units with units.json (code, name, type, parent), legacy.json (old province, district, ward) and legacy-to-current.json. A script builds them from two MIT datasets at fixed versions; licences and versions lie beside them. ThangLeQuoc/vietnamese-provinces-database v5.2.0 gives codes, names and types of today. tranngocminhhieu/vietnamadminunits, commit 7fac8c45, gives the old units and the old-to-new table, but no codes and the names of 2025. The script joins both by province and by the ward name without its type -> verify: a test finds 34 provinces and 3,321 wards, unique codes, a parent for every ward, 63 old provinces and 10,040 old wards, and at least one code for every old ward. The province codes are compared by hand with annex I of the decision
3. identity.proto: enum Province with the official codes as numbers (PROVINCE_HA_NOI = 1, PROVINCE_HO_CHI_MINH = 79), named without the type of the unit, because Đồng Nai, Quảng Ninh and Bắc Ninh became cities in 2026 and kept their codes; Address and both requests get province and ward_code; city, district and ward go away. Names in the response are read-only and come from the data -> verify: a contract test keeps the enum and units.json equal
4. identity: migration that replaces the three text columns with province_code and ward_code. There is no real data, so nothing is converted. Create and update refuse an unknown province, and a ward that is not in the province -> verify: unit tests over an in-memory store, one Postgres test, and a property: every ward of the data is accepted with its own province and with no other
5. order: CalculateShippingFee and the checkout take the enum; isMajorCity becomes a set of two codes. The confirmed address is compared by codes. The order keeps the names as text in its own copy, because a unit can be renamed later -> verify: a table over all 34 provinces, and no comparison of names is left in the code
6. One Go package and one TypeScript package read the same files. The wards of a province are loaded on demand, not with the page -> verify: the size of the address form in the first load stays within 5 KB of today
7. Buyer form: province, then ward, both with a search that ignores accents. Tab "Địa chỉ cũ": province, district, ward. One target is filled in; several targets are offered as a choice -> verify: component tests for one target, several targets, a changed province that clears the ward, keyboard use, and axe
8. Product page, checkout, order pages, data export, the packing slip and the seeds show names from the code -> verify: the present tests with the new fixtures
9. E2e: the one main journey that enters an address uses the new form; no further scenario -> verify: it is green on a feature env

**Proof.** Red first: "Ha Noi" gets the fee of the rest of the country today. After the change no text can be sent, and Hà Nội costs 20,000 whichever tab was used.

**Depends on.** The PR of the missing test types (order, identity and buyer app)

**Touches.** contracts/platform/{identity,order}/v1, contracts/admin-units, buf.yaml, contexts/identity/identity, contexts/ordering/order, edge/gateway, packages/go, packages/web, apps/buyer, apps/seller (packing slip), tools/seed, e2e, openspec

**Risks.** The fields leave the contract, so buf breaking needs a narrow exception in buf.yaml, as D6 describes. In the table 471 of the old wards lie in 2 to 5 wards of today; the form must ask and never guess. Units keep changing: in 2026 three provinces became cities and 22 communes became wards, with the same codes. A later update of the data files must be enough, without a contract change. The dataset is community work: the counts and the province codes are checked, single wards are not.

**Decisions**

- A list for wards, not an enum. Reason: 3,321 values change with every reform, and an enum would need a contract change each time.
- The old units are only a way to enter an address. Reason: two stored systems would need two fee rules and two lists in every report.
- Open for the owner: since the reform Hồ Chí Minh includes the former Bình Dương and Bà Rịa - Vũng Tàu. The default is that the whole province 79 costs the inner-city fee.

**State 2026-12-25.** Branch `feat/address-units` (local, old base): the unit data in `contracts/admin-units` and its tests are done. The service, the forms and the migration are not started.

## K17. The rest of the closed value lists

Size M, value high. Covers N-26.

**Goal.** A value with a fixed set travels as an enum or a code, unknown values are refused, and people read a Vietnamese label. The first half is in PR 172.

**State 2026-12-25.** Branch `feat/typed-sets-contract` (local, 31 commits, base `8fedf5547`). Contract, Go services and `ai` are written test-first. The last commit is `wip`: the web half is unfinished and untested. Nobody has reviewed the branch.

**Steps**

1. Merge `main`; verification migration 0003 and promotion migration 0003 are free when wave 4 (0002) and PR 172 (0002) are in -> verify: the migration tests
2. Finish the web half: voucher refusal in both buyer modals, wallet entries and plan limits in the seller app, KYC document type and reject reasons, report and moderation reasons, share target -> verify: `npm run check` of the three apps
3. Review the whole diff against the finding list (`~/.cache/agora-env/strings/scan.json` on the owner's machine), then gate and e2e -> verify: green

**Items.** Voucher refusal reasons (`con-01`), wallet entry type and status (`con-02`), voucher codes without case (`con-08`), KYC document type chosen by the seller: CCCD, passport or business licence (`con-10`) and reject reasons (`con-11`), plan limits with an explicit "unlimited" (`com-09`), one list of report reasons (`ppl-4`, `web-11`), saga step (`con-18`), screen flags (`con-21`), share target (`com-15`).

**Touches.** contracts, contexts/growth, contexts/payment, contexts/identity/verification, contexts/ordering/order, contexts/community/engagement, contexts/catalog/listing, contexts/ai/ai, the three apps

## K18. Variant colour and size come from a list

Size L, value high. Covers N-27.

**Goal.** The colour and size filters are right. Today they are guessed from words: "Đèn bàn trang trí" counts as black and white, and "Hồng" cannot be filtered.

**State 2026-12-25.** Branch `feat/variant-options` (local, 13 commits, base `8fedf5547`). The list, the contract field, listing with its migration, search and `ai` are written test-first. The last commit is `wip`: seller form, product page and filters are unfinished and untested. Nobody has reviewed the branch.

**Steps**

1. Merge `main`; the seller form also changed in wave 4 (image upload) and PR 172 (limits) -> verify: build
2. Finish the seller form, the product page, the filters and the seed data -> verify: `npm run check` of both apps
3. Review, gate, and e2e with a new index -> verify: a pink variant is found by its filter, and the lamp is not

**Decisions**

- The seller chooses from a list per category, with "Khác" as free text that never enters the filters (owner, 2026-12-25).

**Touches.** contracts, contexts/catalog, contexts/ai/ai (tag classifier), apps/seller, apps/buyer, tools/seed, e2e

## K19. Login by phone number or email instead of a username

Size M, value high. Covers N-28.

**Goal.** People log in with their phone number or their email. Today "Phuc" and "phuc" are two accounts, and a look-alike name can be registered.

**State 2026-12-25.** Not started; decided by the owner. No design yet.

**Known facts**

- `users.phone` exists and is required; `email` is optional and has a verified date.
- The username is also the public display name.
- The password reset of wave 4 (PR 173, merged) finds the account only in `CreateResetMail` (`WHERE username = $1`), from `RequestPasswordResetRequest.username`. Keep its answer: the same for every input, given before any lookup.

**Open for the design.** One spelling of a phone number, uniqueness of phone and verified email, whether an unverified email may log in, a separate display name, accounts of admins and labelers.

**Depends on.** Nothing open. T3 of wave 5 changes the same login: design both together (plan.md, notes before wave 5)

**Touches.** contracts, contexts/identity/identity, edge/gateway, the three apps, e2e, tools/seed

## V5. E2e runs on released images

Size L, value high. Covers N-29.

**Goal.** Nobody builds the whole system from local code to run e2e. A contributor of one unit runs the tests of that unit; a system on their machine is optional and builds only the unit they change.

**State 2026-12-25.** The owner agreed to the direction; no design yet. The deploy plan `plans/context-deploy` (sections 5 and 6, packages A5, B1, B2) covers a part. Decide first which plan carries this.

**Known facts**

- `agora_env.py` builds every unit that differs from `main`: 7 were asked for, 25 were built.
- The registry holds images of 5 Go units; web and Python units are not released.
- The web images hold their addresses from the build, so one image cannot serve two environments.
- About 60 of 534 e2e Python files call Docker, Kafka or a database directly.
- The scenarios assume data that others created: see the recsys item in V6.

**Open for the owner**

- What a PR runs before the merge. Proposed: the unit's own tests and the contract tests; e2e runs after the merge and blocks `staging`.
- Where scenarios live when units become repositories. Proposed: one shared e2e repository.
- Web addresses. Proposed: read when the container starts.

**Depends on.** A5 (PR 169)

## V6. Leftovers of the test rework

Size S, value medium. Covers N-30.

**Steps**

1. Run on a real stack: `RAT-34 nightly chain` and `serving follows a promotion` with the shorter list (`TOP_N=5`, commit `9b5fb09ef` in PR 172). Changed after their last red run, not proven yet -> verify: green
2. Run `tdd` once for PR 172 with its new exemptions -> verify: only the order of the e2e commits is red
3. Run the Langfuse scenarios, among them `eval/consent_sweep` and `eval/eval_erasure`: they use the changed export file. Then tick task 5.2 of the archived change `assistant-card-click` -> verify: green
4. `UNITS=finetune tools/asdlc/ci_local.sh --docker-tools python`: the real image build -> verify: green
5. 18 scenarios in 13 feature files have a lower proof and wait for the owner to delete the files; `ui_components` and `ui_foundation` stay -> verify: `make -C e2e features-check`
6. After PR 169: remove the OpenSearch skip line in the `go` job of `ci_local.sh`, and correct the two sentences in `docs/asdlc/ci.md` and `docs/agents/project.md` -> verify: the job `repo`
7. An erased buyer who uses a voucher reads "promotion unavailable" instead of "account not found" (`order` maps the refusal) -> verify: a red test first
8. The release sum of reservations per listing has no index on `listing_id`; add it when the table grows

## K20. The assistant reads budgets and sizes correctly

Size S, value low. Covers N-31.

**Goal.** "1 triệu rưỡi" and "1 triệu 200" are read whole, and "giày size dưới 42" is not a budget of 42 dong. An existing test holds the bare number after "dưới" as an amount; decide the smallest amount that counts as money.

**Touches.** contexts/ai/ai

## K15. Orders, payments, seller balances and stock are compared every day

Wave 13, size L, value high. Covers N-11.

**Goal.** A difference between an order, its payment, the seller's ledger and the reserved stock is found within a day, with the ids of both sides. Today each step is safe on its own (outbox, idempotent consumers, database checks), but nothing compares the results, so a parked event or a bug stays unseen until somebody complains. K5 is a different comparison, with the provider's own list, and still waits for a merchant account.

**Steps**

1. Two OpenSpec changes that merge one after the other: A money-reconciliation (payment, with one read call in order) and B stock-reconciliation (order, with one read call in listing). Each writes its rules as a table in the spec; read the rules below against the code of that day first, because K1 to K4 change it -> verify: openspec validate --strict
2. A: order.proto gets ListOrderMoney(updated_from, updated_to, cursor) for a service principal with scope order.internal.read: order id, status, payment method, total amount, seller, refunded returns with their amounts. No buyer id and no address. Order gets an index on updated_at -> verify: rpc tests for a user, an admin and a service without the scope, all refused; a paging test with equal timestamps
3. A: payment migration: reconciliation_items(rule, subject_id, ours, theirs, first_seen, last_seen, resolved_at), unique on rule and subject_id. K5 later adds its kinds to this table instead of its own -> verify: migration test
4. A, rules across the services: (1) an online order that is PAID, SHIPPED or COMPLETED has one settled payment with the same amount; (2) a settled payment has an order that is not PENDING, and a CANCELLED order is refunded in full; (3) every REFUNDED return has its payment_refunds row. Cash-on-delivery orders are left out until K8f writes entries for them -> verify: one red Postgres test per rule with a planted difference, and one clean run without items
5. A, rules inside payment: (4) every settled payment has one ORDER_SETTLEMENT entry with its id as reference, and the commission of its rate; (5) the payment_refunds of a payment add up to refunded_amount, and each has its REFUND_DEDUCTION once the seller was credited; (6) a payout that is pending or completed has one debit, a rejected one also has its reversal -> verify: as in step 4
6. A: the job runs with lifecycle.Every at 02:30 Vietnam time under an advisory lock and reads orders changed in the last 3 days plus all open items. A difference counts only when two runs at least 15 minutes apart see it, so an event still on its way is not reported. A difference that is gone gets resolved_at. If order cannot be reached, the run fails and resolves nothing -> verify: tests with a fixed clock for a late event, two replicas, a repeated run and an order service that is down
7. B: listing.proto gets BatchGetReservations(ids, at most 200) for a service principal. A job in order compares both sides, which share the reservation id (order/internal/order/saga.go, ReservationID): a cancelled order holds no committed stock, and a live order has no released reservation. Same table shape and same two-run rule -> verify: red Postgres tests for lost stock and for stock sold twice
8. A one-time full run by command, with -from and -to, for use after a restore (C9) -> verify: it finds a planted difference that is older than 3 days
9. Gauge reconciliation_open_items{rule} in payment and order, a last-success time, and two alert rules in the file of F3: open items above 0, and no successful run for 26 hours -> verify: promtool tests
10. docs/runbooks/reconciliation.md: one short section per rule with the likely cause and the existing tool that repairs it (outbox-requeue of F3, cmd/dlq-redrive, the admin refund) -> verify: plant one difference, follow the page, and the item is resolved in the next run

**Proof.** Red first: on a stack, park the PaymentSettled row of one payment; the order stays PENDING although the money was taken, and nothing reports it. After the change the command lists that payment under rule 2, the gauge is 1, and after the requeue the next run sets it to 0. A full e2e run on clean volumes ends with no open item; a remaining one is a finding, not noise to filter.

**Depends on.** K4 (last change of refunds before the xu chain); K10 (order.proto); F3 (metrics export, alert file and requeue command)

**Touches.** contracts/platform/{order,listing}/v1, contexts/payment/payment, contexts/ordering/order, contexts/catalog/listing, packages/go/gen, infra/observability/prometheus, infra/gitops/platform/monitoring, docs/runbooks, openspec

**Risks.** A rule that is slightly wrong reports good orders, and people stop reading it; the full e2e run without items is the guard. K2 adds states in which money waits on purpose (unmatched_money), which are not differences. The xu chain changes the amounts, so a stale rule would block it; see the rules between packages.

**Decisions**

- It reports and never repairs. Reason: an automatic repair of money hides the bug that caused it.
- Each service compares what it owns by asking the other through a call, not by reading its database, and not in the warehouse, which receives the same events and would miss the same ones.
- No admin screen. Reason: the reader is an operator, and edge/gateway policy.go is taken by K8a in this wave. K5 can add the screen.
- Before the xu chain, not after it. Reason: K8c, K8d and K8f rewrite the money arithmetic, and this check is what shows a mistake there.

## K8a. One xu account in promotion, with lots that expire after 12 months

Wave 13, size L, value high. Covers P2-Q30 (first part), Owner decisions 2 and 4.

**Goal.** A buyer has one xu balance. The daily check-in (200 xu) and released referral rewards go into the same ledger. Every amount carries its own expiry date and the oldest is used first.

**Final corrections**

- Replaces the first part of K8. Check the erasure mark of F6 in the transaction that books xu. Name the buf.yaml entry exactly; K8b removes it. Keep XU_CHECKIN_AMOUNT as a code default of 200 and leave infra/compose/services.yaml alone, because F3 edits it in the same wave; K8e adds the e2e overlay. It edits engagement after P4, so it removes only the check-in and loyalty parts.

**Steps**

1. OpenSpec change xu-one-account with an ADR 'Promotion owns xu'. Deltas on engagement-sdk-runtime, engagement-user-erasure, promotion-service-runtime, promotion-user-erasure, referral-service, my-vouchers and the two contracts -> verify: openspec validate --strict
2. Promotion migration (next number). xu_accounts(user_id PK, streak, last_checkin) is the lock row. xu_lots(id, user_id, kind CHECK_IN|REFERRAL|RETURN, source_id, amount, remaining, earned_at, expires_at), unique (kind, source_id), CHECK 0 <= remaining <= amount. xu_entries(id, user_id, kind, amount, ref, created_at), unique (kind, ref), append-only. No stored balance: the balance is the sum of remaining over lots with expires_at in the future -> verify: Postgres test with 20 parallel writers: the sum of the entries equals the sum of remaining over all lots, lots that are expired but not yet swept included
3. One function books an earning: check the erasure mark of F6, lock the account row, insert the lot and the entry in one transaction. expires_at is the end of the same Vietnam calendar day 12 months later; 29 February becomes 28 February -> verify: table test for 29 February, 31 December and 23:59 Vietnam time
4. Contracts: XuService with CheckIn, GetMyXu (balance, streak, last check-in, amount and date of the next expiry) and ListMyXuEntries(page). Remove CheckIn and GetLoyalty from engagement.proto with a narrow buf.yaml entry -> verify: contract tests, zero-hit grep for GetLoyalty outside history
5. Move the check-in out of engagement: delete rpc/loyalty.go, store/loyalty_pg.go, CheckInCoins (store/engagement.go:26, 10 today), the tables checkins and loyalty_accounts, their erasure steps (store/erase_pg.go:42-43) and the gateway forwarders. The new source_id is user and Vietnam day, as K6 defines it. The amount is the setting XU_CHECKIN_AMOUNT, default 200, checked > 0 at start -> verify: the check-in tests of K6 pass in promotion; edge test: a visitor is refused; two parallel check-ins book one lot
6. NewReferralHandler (consumer/consumer.go:163-185) skips ReferralRewardReleased today. Book it for referrer_id with amount_xu, reward_id as the source and released_at as earned_at -> verify: a redelivery and a second envelope with the same reward_id book once; a record without reward_id, referrer_id or released_at, or with an amount <= 0, goes to the DLQ
7. Expiry sweep each hour: for lots with expires_at in the past and remaining > 0, set remaining to 0 and write one EXPIRE entry with the lot id as ref, in batches, under the account lock. Nothing may ever add to a lot whose expires_at has passed, swept or not, so a lot expires once -> verify: test with a stopped sweep: reads ignore the lot at once; two sweeps at once write one entry
8. EraseUser (store/erasure.go:22) deletes the account, lots and entries. The deletion screen in apps/buyer says that the remaining xu are lost and shows how many -> verify: erasure test that also applies a late reward event and a late check-in; vitest
9. apps/buyer: LoyaltyWidget reads XuService and shows balance, streak and 'X xu hết hạn ngày dd/mm/yyyy'. New page /account/xu with the history in plain words. The referral page links to it. If the call fails, show 'Chưa tải được số xu', never 0 (lib/gateway/engagement.ts:279-293 returns 0 today) -> verify: vitest, including the failed call
10. Admin card on the voucher page from GetXuLiability (scope promotion.admin): open xu, xu that expire in the next 30 days, and xu earned in 30 days by source -> verify: rpc and policy pin test, vitest
11. Update units.yaml, CONTEXT_MAP.md (ReferralRewardReleased now has a consumer; check-ins and loyalty leave the Community row and the weak-spots list), READMEs and FEATURES.yaml -> verify: repo-doctor and docs-sync

**Proof.** Red first: a buyer with a released reward and check-in coins sees two separate numbers today, and neither expires. End to end: check in and receive a referral reward, see one balance of 10,200 xu, check in again on the same day and see no change. Store test with a fixed clock: the check-in lot is gone after 12 months while a younger lot stays.

**Depends on.** K6 (Vietnam day of the check-in); F6 (erasure mark); K7 (keeps and reviews ReferralRewardReleased; same files units.yaml, CONTEXT_MAP and policy.go); K12 (merge order of promotion migrations); M7 and D5 (D5 must keep ReferralRewardReleased)

**Touches.** contracts/platform/{promotion,engagement}/v1 and contracts/buf.yaml, contexts/growth/promotion, contexts/community/engagement (removal), edge/gateway/internal/edge, apps/buyer/src/features/{engagement,home,account,privacy}, apps/admin vouchers page, docs/adr, docs/architecture/CONTEXT_MAP.md, units.yaml, e2e, openspec

**Risks.** Xu are a promise worth money from the day they can be spent, so the ledger rules must be proven here. A year of check-ins is at most 366 lots per user, which is small enough to sum on each read. Local balances start at 0 again.

**Decisions**

- Promotion owns the account. It already consumes referral.events, is part of the checkout saga with voucher and flash holds, and handles erasure. Payment holds real money, and xu must never become cash, so the two ledgers stay apart. A new service would add a database and a deployment for a few tables.
- Lots instead of one number: without lots, 'oldest first' cannot be answered.
- No stored balance. It would be a second truth, and an expiry would make it wrong until the sweep runs.
- The check-in moves with the account: one transaction, no new topic, no delay on the screen.
- The account is useful alone: one number and honest expiry dates. No text promises spending until K8e.

## C6. The labelling screens work on the cluster

Wave 14, size M, value low. Covers X-17.

**Goal.** The eval service runs on the cluster, so the labeler, batch, review and labelling screens of the admin app answer. When somebody wants to label, eval and ai are pointed at the Langfuse that compose already runs. Today the gateway names eval:50067 (infra/gitops/services/gateway.yaml), but units.yaml marks eval as cluster: none. The labelling queue is filled only from Langfuse traces (contexts/ai/eval/internal/snapshot/poller.go, poll), so eval alone gives working but empty queues.

**Corrections**

- Add eval to the exact caller lists of C2 (gateway and ai call it, it calls identity).

**Final corrections**

- Add eval to the exact caller lists of C2 (gateway and ai call it, it calls identity). Runs in wave 14, not beside K8a or K8d.

**Steps**

1. Change A eval-on-cluster (deltas for deploy-runtime and eval-service-ops). Red tests: NOT_IN_CLUSTER in test_deploy_go_sdk_v1_manifests.py becomes empty and units.yaml says cluster: chart -> verify: red, because services/eval.yaml is missing
2. services/eval.yaml: port 50067, liveness probe, migrate, secrets, UPSTREAM_IDENTITY_ADDR identity:50053, allowFrom [gateway, ai] as units.yaml declares. The policy of identity already admits eval. Add agora-eval to envs/local.yaml -> verify: agreement, wiring and policy tests
3. platform/postgres/postgres.yaml: add eval to SERVICES and give eval_svc CREATEROLE in both the init script and the postgres-users job, as compose does (infra/compose/postgres-init/10-create-service-databases.sh, last lines) -> verify: the eval migrate job succeeds on an existing and on a new cluster
4. vault-config.yaml: add eval to SERVICES. Generate EVAL_USER_HMAC_KEY, EVAL_PSEUDONYM_KEY and EVAL_RO_PASSWORD once. Keep them, and any LANGFUSE_* key an operator added, on every re-run, because the job overwrites the whole entry of a normal service (vault-config.yaml:129). Teach the key scan of test_config_agreement.py these names -> verify: a test runs the seed script twice against a stub and sees the same values; no literal in the repo
5. On kind: open the labelers, batches and label pages as the first admin -> verify: they load without an error, a labeler can be created and can sign in, and the queue says that there is no task. eval stays Healthy without Langfuse
6. Change B label-with-compose-langfuse: LANGFUSE_BASE_URL of eval and ai points at the compose Langfuse on the laptop (host port 3030). First check from a pod that host.docker.internal:3030 answers; if not, join the Langfuse container to the kind network, as bootstrap.sh does with the registry -> verify: the health address answers from a pod
7. Change B: infra/cluster/langfuse-link.sh with targets langfuse-link and langfuse-unlink. Link writes the project keys of the compose file and one shared user-hash key into svc/eval/config and svc/ai/config with vault kv patch, refreshes both ExternalSecrets and restarts both pods. Unlink removes the keys -> verify: no key in infra/gitops; with Langfuse stopped the assistant still answers in normal time
8. Fill it with synthetic traces only: ask the assistant some questions through the gateway, wait for the poll, then create a batch and label one item in the browser -> verify: the queue shows a task, the label is stored and the batch report counts it
9. Update the gitops README, AGENTS.md, CONTEXT_MAP.md, the first-deploy checklist and BACKLOG.md -> verify: repo_doctor

**Proof.** Change A: the admin pages answer on the cluster and make smoke stays green. Change B: one synthetic conversation travels from Langfuse to a stored label on the cluster, and unlink brings everything back.

**Depends on.** C2 (policy lists); C3 (admin app and first admin); T7 (masks what ai sends to Langfuse)

**Touches.** infra/gitops/services/{eval,ai}.yaml, infra/gitops/envs/local.yaml, infra/gitops/platform/{postgres,vault-config}, infra/gitops/tests, infra/cluster/Makefile, infra/cluster/langfuse-link.sh, units.yaml, docs/architecture/CONTEXT_MAP.md, AGENTS.md, openspec/specs/deploy-runtime, openspec/specs/eval-service-ops

**Risks.** Docker has about 12 GB here. Start only the Langfuse services of compose, not the whole stack. Whether a pod reaches the laptop port was not tested. Without Langfuse, eval logs a failed poll each minute; that is expected and the README must say so. Behaviour labels stay empty, because the chart has no volume for the analytics export; add it only when somebody needs them.

**Decisions**

- Langfuse is not deployed to the cluster. Reason: it needs a web, a worker and three stores as new manifests, while compose already runs the same real Langfuse on this machine.
- The keys go into Vault by a script and not into git.
- Only synthetic conversations. Reason: labelling real ones waits for the DPO answer P1-09.8.

**Waits for.** Labelling real conversations needs a real language model (C7), real buyers and the DPO answer P1-09.8. A real environment also needs its own Langfuse, or eval stays without tasks there.

## K8b. Xu are held in the checkout and given back when an order ends unpaid

Wave 14, size L, value high. Covers P2-Q30 (spending, part 1), Owner decisions 1 and 3 (unpaid endings).

**Goal.** CreateOrder can take an amount of xu. They are taken from the account before the orders exist, split over the orders without losing one xu, and returned exactly once after a crash, an unpaid expiry or a cancel before payment.

**Final corrections**

- Merge voucher-share-cap first as its own change. Remove the buf.yaml entry of K8a. The owner's answer on xu that expired before a cancel is needed before the start; the default is one return lot of 30 days, once. It is the last editor of the checkout saga after K10.
- Owner, 2026-12-24: xu that expired before an order was cancelled or returned come back once, valid for 30 more days.

**Steps**

1. Two OpenSpec changes that merge one after the other: voucher-share-cap (step 2 only) and checkout-xu-hold. Deltas on order-multishop-checkout, order-checkout-correctness, checkout-contract, order-unpaid-expiry, order-lifecycle-guards, order-service-runtime, promotion-user-erasure and the promotion contract -> verify: validate --strict for each
2. voucher-share-cap, a bug of today and useful alone: a shop voucher and a platform voucher can each be as large as the subtotal (promotion voucher_reserve.go:195-215). quoteCheckout then sets the negative total to 0 (order/checkoutquote.go:73-76) but keeps the full platform share, the numbers do not add up, and applyPaidBreakdown drops the breakdown (events/order_paid.go:74-81). Cap the platform share at subtotal + fee - shop discount; the buyer's total does not change. In preview.go:103-108 cap again with a fee of 0 when no address is known -> verify: red test, an oversized pair gives a sum that adds up and an OrderPaidEvent with its breakdown
3. Promotion, service-only RPCs like CommitReservation (never routed at the gateway): GetXuBalance(user_id), HoldXu(checkout_id, user_id, shares[{order_id, amount}]), BindXu(checkout_id), ReleaseXu(checkout_id or order_id). Tables xu_holds(order_id PK, checkout_id, user_id or empty, amount, returned, state HELD|BOUND|CLOSED, expires_at) and xu_hold_lots(order_id, lot_id, amount, returned) -> verify: migration test; a user principal gets PERMISSION_DENIED; edge test that they are not routed
4. HoldXu in one transaction: check the erasure mark, lock the account row, answer a known checkout_id with its stored hold (other shares under the same id are refused), take from live lots ordered by expires_at then id, write one hold and one SPEND entry per order; a share of 0 writes no hold. Too little gives FAILED_PRECONDITION with reason XU_SHORT and changes nothing -> verify: Postgres test, 10 parallel checkouts of 1,000 xu on a balance of 1,000 give one hold; a replay takes nothing more
5. Lock order is always account, hold, lot. ReleaseXu and the sweep first read user_id from the hold, lock that account, then read the hold again under lock -> verify: test with hold, release, sweep and expiry of one user in parallel: no deadlock
6. Hold life: HELD ends after 15 minutes like the stock reservation (order/saga.go:23) and a sweep each minute returns it. BindXu is a compare-and-set from HELD and not expired; a BOUND hold never ends by time. ReleaseXu returns amount minus returned and closes the hold; a repeat returns 0. An unknown id answers success -> verify: race test bind against sweep, 50 runs, one winner; a HoldXu that arrives after its release ends by its own deadline
7. One function gives xu back, for every ending in K8b, K8d and K8f. It fills the lots of that hold, latest expiry first, with their old date, and never touches a lot whose expiry has passed. Xu of an expired lot follow the owner's answer; the default is one RETURN lot of 30 days per return. Xu that came from a RETURN lot which has expired are not renewed: the history shows the return and the expiry -> verify: tests for a live lot, an expired lot that is swept, an expired lot that is not swept, and an expired RETURN lot; the invariant of K8a holds after each
8. EraseUser also empties user_id in the holds and deletes their xu_hold_lots. A release of such a hold is answered as done and books nothing -> verify: erasure test with a completed order that used xu; a late release creates no account
9. Contracts order.proto: xu_amount in CreateOrderRequest, PreviewCheckoutRequest, CheckoutGroupQuote, Order and OrderPlaced; xu_balance and xu_usable in PreviewCheckoutResponse; optional expected_total_amount in CreateOrderRequest. total_amount stays the money the buyer still pays: items_subtotal + shipping_fee - discount_amount - xu_amount. Order value means total_amount + xu_amount -> verify: contract test on the comments and the sum
10. Split over orders after the quote: share = floor(X * payable / total payable), then one xu each to the largest fractions, ties by seller_id. The voucher rule 'remainder to the largest group' could exceed what that order still costs. Multiply with big integers, as store/commission.go:20-27 of payment does -> verify: property test, the sum is exactly X, no share exceeds its order, and X = total gives 0 for every order
11. Saga: new step hold_xu after quote in checkoutSteps (order/checkout.go:231-241), and bind_xu after bind_vouchers. order_sagas.xu_held is set BEFORE HoldXu is called, so a crash at any point leaves a trace. failAndCompensate (saga.go:243) and settleStalePendingSagas (saga.go:453) release by checkout_id; a failed release keeps the saga PENDING for the next sweep, as with vouchers. The xu release also obeys the rule of M2 that a tick stops calling promotion after the first promotion-down error -> verify: fault tests that stop after each step: the balance is whole again and no order exists; an unknown placement result releases nothing
12. xu_amount above the balance gives XU_SHORT. xu_amount above the payable total, or a total that differs from expected_total_amount, gives XU_AMOUNT_CHANGED. Nothing is lowered silently and nothing stays held. A replayed idempotency key returns the first orders -> verify: rpc tests
13. Orders migration: orders.xu_amount and orders.xu_release_owed. The status update to CANCELLED sets xu_release_owed when xu_amount > 0 and paid_at IS NULL (beside flash_release_owed, store/order_status.go:108). A single cancel calls ReleaseXu(order_id) inline within the 2-second budget; the ban pass of M2 does not call inline and leaves it to the sweep, as it does for flash holds. The sweep repeats until done. This covers unpaid expiry, a cancel by the buyer, a cash-on-delivery cancel, ForceFailSaga and the ban cancel -> verify: one Postgres test per reason; in a checkout with two shops only the cancelled order's xu return; migration down, then up
14. PreviewCheckout takes no hold. When promotion cannot answer, the preview still works and says that xu are not available now -> verify: service test

**Proof.** Red first: CreateOrder has no way to use xu, and the oversized voucher pair gives numbers that do not add up. End to end through the API with three shops: 10,001 xu on orders of 33,333, 33,333 and 33,334 dong are split to exactly 10,001; one shop's unpaid order is cancelled and only its share returns; the others expire unpaid and the balance is whole.

**Depends on.** K8a; K10 (last editor of the checkout saga and prices); M2 (ban cancel, same cancel path and sweep rule); M5, M8 and K4 (order.proto and order migrations before this)

**Touches.** contracts/platform/{order,promotion}/v1, contracts/buf.yaml (removes the entry of K8a), contexts/growth/promotion, contexts/ordering/order/internal/{order,store,rpc,upstream,app}, contexts/ordering/order migrations, e2e, openspec

**Risks.** No screen sends xu until K8e, so until then only tests can create such orders. An API caller could do it earlier: a paid order would lose its price breakdown until K8c, a cancelled paid order would lose its xu until K8d, and a cash-on-delivery seller would be short until K8f. Nothing is in production. Promotion becomes needed for the cancel of orders with xu; the owed flag bridges an outage.

**Decisions**

- The order of reductions is: flash price, bundle discount, shop voucher, platform voucher, shipping fee, then xu last. Voucher minimum spend and free shipping look at the item subtotal, so using xu never costs the buyer a voucher or free shipping.
- Xu also cover the shipping fee; otherwise an order below 500,000 dong could not reach 0.
- Xu leave the lots when they are held, not when the order is paid. A double spend is impossible, and no commit call is needed: binding the hold to the orders is the commit.
- One hold per order, taken in one call per checkout. The platform voucher needs a rule about sibling orders (order/cancel.go:73-87); xu do not.
- No split per line is stored. A return names an amount and not an item, and order facts hold gross line prices.
- Xu held in an open order do not expire. The buyer spent them in time.
- The return rule for expired lots belongs here and not in the refund package: an unpaid cancel can already meet an expired lot.
- expected_total_amount protects a buyer who was shown 0 dong and had no payment choice on the screen.

## P9. Trusted sign-up count and personalisation consent rate in the admin app

Wave 14, size M, value low. Covers P1-31, P2-Q33.

**Goal.** The admin sees how many accounts were really created and how many signed-in users accept personalisation, without collecting anything new about people who refuse.

**Corrections**

- Use weeks that start on Monday in Vietnam, the same as the cohorts after K6, not UTC. Test the border at 17:00 UTC on Sunday.

**Final corrections**

- Use weeks that start on Monday in Vietnam, the same as the cohorts after K6, not UTC. Test the border at 17:00 UTC on Sunday. Its dependency on P7 for merge order is gone. Never in one wave with K8a or K8e (policy.go and the admin app).

**Steps**

1. OpenSpec change account-numbers: deltas for identity and admin-insights-panels -> verify: openspec validate --strict
2. identity: one admin-only RPC AccountAdminService.GetAccountStats(from, weeks). It returns new accounts per week, counted from users.created_at, and the consent summary. Weeks start on Monday in UTC, the same as utcMonday in the retention report. Leave out accounts with an admin or labeler role. Erased accounts still count as sign-ups, because EraseOne keeps the row and its created_at (store/account_deletion.go:147-152) -> verify: Postgres test: week borders, an empty week, a labeler, an erased account
3. Same RPC, consent: count accounts that are not erased by their latest PERSONALIZATION record: accepted, refused, no answer. The consents table already holds both answers of signed-in users -> verify: Postgres test: accept then refuse counts as refused; an erased account is not counted; a non-admin is refused
4. edge/gateway: forward the RPC and add it to the admin procedures in policy.go -> verify: edge policy test
5. apps/admin RetentionPanel: show 'Tài khoản mới' from identity, and next to the cohort size the share of new accounts that analytics can see. If identity fails, the cohorts still show -> verify: vitest, including 0 accounts and an identity error
6. apps/admin: a panel with the three consent counts and the rate accepted / (accepted + refused). Below 20 answers show the counts and no rate. State that visitors without an account are not counted -> verify: vitest for 19 and 20 answers

**Proof.** Red first: the Postgres tests of GetAccountStats. End to end: register three accounts through the API and send ten forged sign_up beacons: 'Tài khoản mới' rises by three. Then one user accepts, one refuses and one does nothing, and the panel shows 1, 1 and 1 more.

**Depends on.** T3; M4; D5

**Touches.** contracts/platform/identity/v1, contexts/identity/identity/internal/{rpc,store}, edge/gateway/internal/edge, apps/admin/src/{features/admin/insights,lib/gateway}, e2e/, openspec/specs

**Risks.** Most users answer the cookie banner before they sign in, and that answer is not stored on the account (apps/buyer features/consent/actions.ts returns early without a token). So 'no answer' will be large, and the panel must show it.

**Decisions**

- Count in the identity database, not from UserRegistered. Both are written in one transaction, so the number is the same and cannot be forged. It needs no new consumer, table, consumer group or DLQ topic, and it also covers accounts older than the topic.
- Keep the retention cohorts on the beacon. Their activity data exists only for people who allow analytics, so the real sign-up number as divisor would make retention look too low.
- Divide by signed-in users who answered. This needs no new collection and answers the open question in the backlog.
- Do not copy a cookie choice to an account at login: on a shared computer it can belong to another person.

**Waits for.** Nothing to build. The numbers mean something only with real users. A rate for visitors without an account would need the DPO to allow counting refusals.

## C7. The shopping assistant is proven on the cluster and ready for a real model

Wave 15, size S, value medium. Covers N-10.

**Goal.** The assistant page on the cluster answers with real products from the catalogue, a test proves it, and the steps to connect a real model are written and tried. The backlog text is partly wrong. The page calls ShoppingAssistant (apps/buyer/src/lib/gateway/ai.ts), which finds products through search and listing without RAG (contexts/ai/ai/app/bootstrap/addons/assistant.py). Both addresses are already set on the cluster (infra/gitops/services/ai.yaml). Only the StreamChat call echoes the text, and no screen calls it.

**Final corrections**

- No longer waits for P6 in the ai README. Runs in wave 15, not beside C5 or C6.

**Steps**

1. OpenSpec change assistant-on-cluster (deltas for ai-assistant-grounding and deploy-runtime) -> verify: openspec validate --strict
2. On kind, publish a listing through the API and ask the assistant for its title -> verify: record whether a card comes back. If not, that is the red test to fix, first in the scopes and policies between ai, search and listing
3. Tag the scenario 'A published in-stock listing becomes a card' of assistant_grounding.feature as smoke. Its steps already use the API and wait for a condition -> verify: make -C infra/cluster smoke runs it green
4. Manifest test: ai on the cluster has ASSISTANT_LISTING_ADDR and RECS_SEARCH_ADDR, sets no *_BACKEND value and has no model key in git -> verify: removing one address makes it red
5. docs/runbooks/assistant-model.md: how the owner sets ASSISTANT_BACKEND, CHAT_MODEL, JUDGE_CHAT_MODEL, OPENAI_BASE_URL and OPENAI_API_KEY with vault kv patch, refreshes the secret, restarts ai and goes back. The seed job already leaves the entry of ai alone while AUTH_API_KEYS exists (vault-config.yaml:87) -> verify: try it on kind with a dummy key and OPENAI_BASE_URL set to a closed port inside the pod, so nothing leaves the laptop. The assistant must still answer with the product list, because a failed model call falls back to the fixed reply (shopping.py, LLMAssistantReplier)
6. Correct the words in the ai README and gitops README and remove N-10 from BACKLOG.md -> verify: docs-sync

**Proof.** The grounding scenario is green on the cluster as part of make smoke. With an unreachable model the buyer still gets product cards, and the log holds an error name without the key or the question.

**Depends on.** T8 (removes RAG and its settings); C2 (the policies must admit ai to search and listing)

**Touches.** infra/gitops/tests, e2e/tests/e2e/features/ai/assistant_grounding.feature, docs/runbooks/assistant-model.md, contexts/ai/ai/README.md, infra/gitops/README.md, openspec/specs/ai-assistant-grounding, openspec/specs/deploy-runtime

**Risks.** Vault runs in memory, so the model key is lost when its pod restarts. The smoke run gets a little longer, because the listing must be indexed first.

**Decisions**

- RAG is not built on the cluster. Reason: T8 deletes it, because no product path reads it.
- llm-fake is not deployed. Reason: it gives a person no better answer than the rule-based reply.
- The mock stays the default everywhere, and the owner is not asked again. Reason: standing decision of the owner; the runbook makes the switch a few commands.
- vault-config is not changed. Reason: it already keeps keys that were added to the entry of ai.

**Waits for.** Real language: a provider account and key, which the owner puts into Vault himself, a budget limit, and the DPO answer P1-09.8, because conversations would leave the system.

## K8c. Orders of 0 dong complete, and the seller of an online order is paid in full

Wave 15, size L, value high. Covers P2-Q30 (spending, part 2), Owner decision 1.

**Goal.** An order fully covered by xu or by a voucher becomes PAID without a payment provider. Its seller receives the same money as for an order without xu, and gives it back when the order is cancelled.

**Final corrections**

- Delete the total-0 branch of K2 in StartPayment. The refund of a paid 0 dong order must be in this package, or the seller keeps a credit after a cancel.

**Steps**

1. OpenSpec change xu-settlement: deltas on seller-settlement-credit, seller-refund-deduction, payment-service-runtime, unpaid-order-payment, order-paid-price-breakdown, order-facts, order-lifecycle-guards and notification-order-work -> verify: validate --strict
2. Contracts: PaymentMethod PAYMENT_METHOD_NOT_NEEDED = 5; xu_amount in OrderPaidEvent; xu_credited in the settlement view. applyPaidBreakdown (events/order_paid.go:74-86) includes xu in its sum check, or every order with xu loses its breakdown and its commission. Update the pinned enum tests -> verify: contract tests; red test, an order with xu keeps its breakdown
3. Order: at placement an order with total 0 gets PAYMENT_METHOD_NOT_NEEDED, whatever the buyer chose; its siblings keep the chosen method. Method and payment deadline are decided per order; today one deadline serves the whole checkout and is 0 for cash on delivery (checkout.go:419-423). A client that sends this value is refused. The order keeps the normal payment deadline, so a stuck order expires and gives the xu back. FindReminderDue (store/lifecycle.go:106-111) skips total 0 -> verify: placement test with a mixed cash-on-delivery checkout; no reminder asks for 0 dong
4. The settlement consumer handles OrderPlaced for this method only: insert a PAID transaction with amount 0 and xu_amount, and the PaymentSettled row, in one transaction, only when the order has no transaction yet. The total-0 branch of K2 in StartPayment is then dead: move its function here and delete the branch. StartPayment and CreatePayment refuse such an order -> verify: redelivery gives one transaction; placed then cancelled before the settle ends CANCELLED with the xu back once
5. payment_transactions.xu_amount is copied from the order when the transaction is created -> verify: rpc test; a K2 attempt over a mixed checkout asks the provider only for the money part
6. CreditSettlement refuses amount <= 0 today (store/settlement.go:125) and the handler sends that to the DLQ (settlement/handler.go:194), so the seller of a 0 dong order gets nothing. New rule: credit = money + xu_amount of the transaction + platform voucher share. With a breakdown this equals items + shipping - shop discount. Only when it is 0 is no entry written, without an error -> verify: red tests for an order covered by xu and for one covered by a platform voucher
7. A cancel of a paid 0 dong order must take the credit back in this same package, because a voucher can create such an order today. Plan writes nothing when 0 remains (store/refund.go, RefundRemainder), and ReversalTarget returns 0 when paid is 0 (store/commission.go:29-31). New rule: a cancel of a PAID payment with amount 0 writes one refund row with amount 0, sets REFUNDED, claws back the whole credit and reverses the whole commission. Relax the check requested_amount > 0 and payment_refunds_zero_only_return_chk for source ORDER_CANCEL only. bookEarlyRefunds skips rows with amount 0 today and must handle this one -> verify: red Postgres tests, the cancel before and after the credit both end at seller net 0; a redelivery adds nothing
8. Commission stays on items minus shop discount (payment/settlement.go:27-34) at the same rate; xu do not change it -> verify: the ledger of the same order with and without xu gives the same net amount
9. Seller texts: 'Đơn mới' (notification events/order.go:103-115) and the seller order tables show the order value, not 0 dong. The order detail shows 'Người mua trả' and 'Agora trả bằng xu' -> verify: handler tests and vitest
10. Order facts stay gross line values, so revenue, GMV and forecast do not change with xu. A 0 dong order enters the facts through OrderPaidEvent -> verify: analytics test, the same order with and without xu gives equal facts and features.lock is unchanged
11. Referral: OrderCompleted.total_amount is the money paid, so signal (d) of K7 holds a reward whose first order was bought with xu -> verify: referral test

**Proof.** Red first: an order with total 0 is dead-lettered at the settlement and its seller has balance 0. End to end: one buyer pays an order of 100,000 dong fully with xu, another pays 60,000 dong and 40,000 xu online. The first order is PAID without a pay page. Both sellers get the same credit and commission as for a plain order. A paid order covered by a platform voucher is cancelled and its seller's net is 0.

**Depends on.** K8b; K1 and K2 (payment methods and attempts); K3 (last editor of the payment store); M3 (payout queue and hold rule); M5 (order facts)

**Touches.** contracts/platform/{payment,order}/v1, contexts/payment/payment/internal/{payment,store,settlement,rpc}, contexts/payment/payment migrations, contexts/ordering/order/internal/{order,store,events}, contexts/messaging/notification/internal/events/order.go, contexts/analytics/analytics and contexts/growth/referral (tests), apps/seller order views, packages/web/contract, e2e, openspec

**Risks.** The platform pays real money for xu once payouts are real; K8e shows how much. Until K8d a mixed order that is refunded books the xu part of the seller's deduction under the voucher type; the net amount is right, only the label is not, and no xu go back to the buyer.

**Decisions**

- The platform funds xu. There is no platform account in the ledger; the cost is the sum of xu_amount minus the returned xu, shown to the admin.
- A 0 dong order is settled by an event and not by the buyer's browser, so closing the tab cannot leave it unpaid.
- A 0 dong order chosen as cash on delivery counts as paid online. There is nothing to collect, its refund can run in the system, and it pays the normal commission.
- A separate method value instead of COD or a mock method: every 'is it COD' test in the code then gives the right answer.
- The xu part of the credit comes from the payment row and not from the event, so a missing breakdown cannot leave the seller short of xu.
- A buyer cannot return an order that cost 0 dong and 0 xu because a voucher covered it. There is nothing to give back; the code answers this today (ErrNothingToReturn).

## K8d. Refunds of online orders give back money as money and xu as xu

Wave 16, size L, value high. Covers P2-Q30 (endings, online), Owner decision 3.

**Goal.** Whatever ends an order that was paid in the system, the buyer gets both parts back in the proportion used, once, and the seller gives back exactly what he received for it.

**Final corrections**

- It is the only package in wave 16. Keep the refund tests for orders without xu unchanged and green. The new consumer in promotion needs its topic in topics.txt and redpanda.yaml in the same PR.

**Steps**

1. OpenSpec change xu-refunds: deltas on payment-cumulative-refunds, return-refund-settlement, seller-refund-deduction, seller-payout-holdback, order-dispute-refund, promotion-service-runtime, notification-order-work and ui-orders -> verify: validate --strict
2. One shared function in packages/go: xu returned after a total refunded value T = floor(xu * T / order value); one refund gives the difference to the total before it, and the rest is money. The last refund closes both parts to 0 -> verify: property test, any split of refunds sums exactly to money and xu, and no single part is negative or above its rest
3. Payment: refund amounts now mean order value. Plan (store/refund.go) computes the rest as amount + xu_amount minus both refunded parts. New columns payment_transactions.refunded_xu and payment_refunds.xu_amount. Change every check that compares amounts: payment_refunds_applied_chk (amount + xu_amount <= requested_amount), zero_only_return_chk, partially_refunded_chk, refunded_full_chk, a new 0 <= refunded_xu <= xu_amount, and RefundedStatus. The split is made under the payment row lock that already orders every refund -> verify: store tests for amount 0 with xu, two parallel partial refunds, and unchanged results for orders without xu
4. Seller entries: REFUND_DEDUCTION for the money part, skipped at 0; new type XU_CLAWBACK for the xu part; commission reversal and voucher clawback use refunded value / order value, because paid can be 0. The voucher share is credit - amount - xu_amount. The same in bookEarlyRefunds (store/settlement.go:177). The K8c rule stays for an order value of 0 -> verify: a full refund brings the seller's net to 0 for money only, xu only and mixed, whether the refund comes before or after the credit
5. Add XU_CLAWBACK in every place that lists the types: wallet_ledger_type_sign_chk, reference_required_chk, heldCreditsSQL (store/ledger.go:290-297) and OrderSettlement (store/settlement.go:257-277), whose default branch would otherwise overwrite the refund sum -> verify: red tests, a refunded sale inside the hold window is no longer held, and the settlement view adds up
6. The event PaymentRefunded of K4 gains xu_amount and is written when money or xu > 0. K3 sends only the money part to the provider and nothing at 0 -> verify: outbox test; provider test with a refund of only xu
7. Promotion: new consumer group promotion.payment on payment.events with its own DLQ topic (topics.txt, redpanda.yaml, units.yaml, CONTEXT_MAP). ReturnXu(order_id, refund_key, amount) uses the return function of K8b, is idempotent on the key and never returns more than the hold still has, so a release and a refund of the same order cannot both pay. A hold without a user (erased) is acknowledged without a booking; an unknown hold is an error -> verify: tests for redelivery, a cancel that races a settled payment in both orders, and an erased buyer
8. Order service in values: the cap of a return is total_amount + xu_amount (order/return.go:52 and events/dispute.go:134 pass TotalAmount today); lockReturnOrder (store/return.go:424-438) and goods_amount of M5 add xu; direct_refunded_amount of K4 stores money plus xu -> verify: red test, a 0 dong order can be returned; the sold count reverses at the full goods value
9. ReturnRefunded and the buyer texts: for an order with xu the message says that money goes back to the payment method and xu to the xu account; the exact parts are on the order page, read from the refunds -> verify: handler tests, vitest
10. One table-driven test over the online endings: unpaid expiry, buyer cancel before and after payment, ban cancel (M2), return refunded by the seller, by the system after 3 days (M1) and by a ruling, partial returns, direct refund (K4). Each for money only, mixed, xu only, and with a platform voucher -> verify: after each row the buyer has both parts, the seller's net is right, and the entries equal the lots

**Proof.** Red first: cancelling a paid order bought with xu gives no xu back, and a 0 dong order cannot be returned. End to end: an order of 60,000 dong and 40,000 xu; a return of 50,000 gives 30,000 dong and 20,000 xu, a second one of 50,000 gives the rest, and the seller's net is 0.

**Depends on.** K8c; K3 (provider refunds); K4 (PaymentRefunded event and direct refunds in the order service); M1, M2, M5 and M8 (the endings themselves)

**Touches.** contracts/platform/{payment,order}/v1, packages/go (split function), contexts/payment/payment/internal/{payment,store,settlement}, contexts/payment/payment and contexts/ordering/order migrations, contexts/ordering/order/internal/{order,store,events,rpc}, contexts/growth/promotion/internal/{consumer,store,app}, contexts/messaging/notification/internal/events/order.go, infra/compose/topics.txt, infra/gitops/platform/infra/redpanda.yaml, units.yaml, CONTEXT_MAP.md, apps/buyer and apps/seller return views, e2e, openspec

**Risks.** This package changes the refund arithmetic for every order, so the tests for orders without xu must stay green unchanged. If promotion is down, money returns first and xu follow later. If the event is dead-lettered, the buyer waits for a replay; the DLQ alert covers it.

**Decisions**

- Payment makes the split for every order it holds, because its row lock already orders cancels, returns and direct refunds.
- Promotion learns of it by event. A call from payment to promotion would be a new direction (docs/architecture/CONTEXT_MAP.md, synchronous calls).
- Shipping is part of the value, so a refund that includes shipping returns both parts too.
- A direct refund (K4) has the same split. Its amount means order value, up to money plus xu.
- A refund of xu never sends money and a refund of money never creates xu.

## K8f. Cash on delivery: the seller gets the platform share, and a return gives the xu back

Wave 17, size M, value high. Covers P2-Q30 (cash on delivery), Owner decisions 1 and 3.

**Goal.** The seller of a completed cash-on-delivery order receives the xu and voucher part from the platform. A return gives the buyer his xu back without waiting for the seller's word, and the seller gives his share back.

**Final corrections**

- Goes before K8e, although its letter comes later. Credit and reversal of the platform share stay in one package.

**Steps**

1. OpenSpec change cod-platform-share: deltas on seller-settlement-credit, seller-payout-holdback, return-refund-settlement, order-dispute-refund, order-user-obligations, notification-order-work and ui-orders -> verify: validate --strict
2. Contracts: OrderCompleted gains xu_amount and platform_discount_amount, always the full amounts of the order. New order event CodPlatformShareReversed(return_id, order_id, seller_id, xu_amount, platform_discount_amount) -> verify: contract tests
3. Payment ignores OrderCompleted today (settlement/handler.go:80-84). For paid_online = false with a xu or platform voucher share, write one entry COD_PLATFORM_SHARE for the seller with reference order_id; no payment_transactions row -> verify: Postgres test, one entry on redelivery; an order without a share writes none
4. Table cod_share_reversals(return_id PK, order_id, seller_id, amount). The reversal event always stores its row. Under the seller lock the entry COD_SHARE_REVERSAL with reference return_id is written when the credit exists; the credit path books the rows that came first, the same pattern as bookEarlyRefunds -> verify: tests for a return before and after completion, both in either event order: the seller's net is right
5. Add both types to wallet_ledger_type_sign_chk, reference_required_chk and the payout hold. heldCreditsSQL finds deductions only through payment_refunds (store/ledger.go:290-297), so this credit needs its own part that joins cod_share_reversals -> verify: hold test, a share is held for the window and a reversed share is not held
6. Return of a cash-on-delivery order: under the order row lock the order service computes the split with the function of K8d over the returns already valued, and does the same floor rule for the voucher share. It stores order_returns.cash_part, xu_part, voucher_part, valued_at and xu_return_owed and writes the reversal event in the same transaction -> verify: store test, any split of returns closes all parts to 0
7. This happens once, at the first of: the seller records SETTLED_OUTSIDE; 3 days have passed since the approval; an admin rules for the buyer. It applies to orders with xu or a platform voucher share. Afterwards APPROVED -> REJECTED is refused for this return -> verify: Postgres tests for the three ways, two at once, and reject against the 3-day sweep: one winner
8. The xu go back by a direct call from order to promotion, ReturnXu(order_id, return:<return_id>, xu_part), tried inline and repeated by a sweep while xu_return_owed is set. The call direction exists already -> verify: test with promotion down: the return keeps its state and the xu follow once
9. Screens: the seller sees how much cash to give back and that the platform share is paid when the order is completed; the amount to collect on the label is total_amount only. 'Agora không giữ tiền của đơn COD' (M8) gets the addition that the xu part was returned -> verify: vitest, handler tests
10. Extend the table test of K8d with cash on delivery: cancel before shipping, return before completion, return after completion, partial returns, a ruling, and an erased buyer; each with money only, mixed, and with a platform voucher -> verify: buyer, seller and entries are right after each row

**Proof.** Red first: the seller of a cash-on-delivery order with a platform voucher never receives the platform's share today. End to end: an order of 60,000 dong cash and 40,000 xu is completed and the seller gets 40,000 dong from the platform. A return of 50,000 is approved; 3 days later the buyer has 20,000 xu back even if the seller does nothing, and the seller's share is 20,000.

**Depends on.** K8d; M1 and M8 (cash-on-delivery return endings, status_changed_at); M3 (payout hold)

**Touches.** contracts/platform/order/v1, contexts/payment/payment/internal/{store,settlement} and migration, contexts/ordering/order/internal/{order,store,events,rpc} and migration, contexts/growth/promotion/internal/rpc (ReturnXu), contexts/messaging/notification/internal/events/order.go, apps/buyer and apps/seller order and return views, e2e, openspec

**Risks.** A seller can complete a cash-on-delivery order himself, so he could claim the platform share for a sale that never happened. The payout hold and the admin's look in K8e are the brake. The seller still returns the cash part outside the system; only the xu part is certain.

**Decisions**

- Credit and reversal are in one package. A platform voucher on a cash-on-delivery order exists today, so paying the share without the reversal would leak money at once.
- Both events carry full amounts. No 'before or after completion' flag is needed, because the ledger adds up in any order.
- The xu part does not go through payment: payment has no transaction for this order, and order already calls promotion.
- The voucher share is paid too. It is missing for cash-on-delivery orders today, and one entry per order is simpler than two rules.
- The xu part does not wait for the seller's word. The platform holds that part and can keep its own 3-day promise.
- No commission is taken on cash-on-delivery orders, as today.

## K8e. Buyers use xu at checkout, and the admin sees who earns from them

Wave 18, size L, value high. Covers P2-Q30 (screens and abuse), Owner decision 1.

**Goal.** The checkout offers xu in clear words, every order screen shows money and xu apart, and unusual use of xu is visible before a seller is paid out.

**Final corrections**

- The owner's answer on whether a new account may spend xu is needed before the start; the default is yes. Set a high XU_CHECKIN_AMOUNT only in an e2e overlay.
- Owner, 2026-12-24: an account can spend xu only after one completed order that was paid at least partly with money. This replaces the default 'yes, at once'. The order service checks it when it accepts an amount of xu, and the checkout says why xu cannot be used yet. Earning is not limited. Test: a new account is refused, also through the API; an order paid only with a voucher does not count; the same account can spend after its first completed money order.

**Steps**

1. OpenSpec change checkout-xu-ui: deltas on ui-cart-checkout, checkout-coherence-ui, ui-orders, seller-payout-holdback, buyer privacy screen and promotion-admin-contract -> verify: validate --strict
2. Checkout step 'Thanh toán': a switch 'Dùng xu' under the vouchers: 'Bạn có 35.200 xu (1 xu = 1đ). Dùng 35.200 xu để giảm 35.200đ'. It uses min(balance, total); the numbers come from PreviewCheckout. The choice lives in the URL as xu=1, like pay and the voucher codes. With 0 xu the line explains how to earn them -> verify: vitest for 0 xu, part of the total, the whole total, and promotion down
3. OrderSummary and CheckoutGroups show rows in the order of calculation: Tạm tính, Giảm giá combo, Giảm giá, Phí vận chuyển, Xu, Còn phải trả -> verify: vitest, the rows add up to the total
4. Total 0: the payment choices are hidden with 'Đơn này không cần thanh toán', and after 'Đặt hàng' the buyer lands on the order and not on the pay page. The order is settled by an event a moment later, so the page says 'Đang xác nhận đơn' until it is PAID. With several shops only orders that still cost money go to the pay page -> verify: vitest with one shop at 0 and one above, and with an order that is still PENDING
5. PlaceOrderForm sends the exact xu_amount and expected_total_amount of the preview. XU_SHORT and XU_AMOUNT_CHANGED reload the preview with 'Số xu của bạn hoặc giá đơn vừa thay đổi. Hãy kiểm tra lại đơn hàng' -> verify: action test
6. Order list and detail: 'Đã dùng 35.200 xu'. The cancel dialog and the return form name both parts before the buyer confirms, for example 'Bạn nhận lại 64.800đ và 35.200 xu'. The return form's limit is the order value, not totalAmount (ReturnRequestModal.tsx:44 and :165) -> verify: vitest, including a 0 dong order
7. The page /account/xu shows spent, returned and expired entries with links to the orders, and the rules in five short lines: how to earn, 1 xu = 1 dong, 12 months, what happens on a cancel, never cash -> verify: vitest
8. Payout queue (M3): each row shows the seller's xu-funded income of the last 30 days, online and cash on delivery, and its share of his sales. At 30 percent or more, and at least 1,000,000 dong, the row is marked 'Cần kiểm tra' with a link to his orders. Both limits are settings. Nothing is blocked automatically -> verify: payment store test at both limits, one query per page, vitest
9. Admin card: add xu held, spent, returned and expired in 30 days -> verify: rpc test against the entries
10. Apply the owner's answer on who may spend xu. If a first money purchase is asked for, the order service checks its own table for a completed order with total_amount > 0, in CreateOrder and in the preview, which answers xu_usable = false with the reason -> verify: rpc tests for a new account and after the first completed order
11. Metrics without user ids. Promotion: xu earned, spent, returned and expired, and HELD holds older than 30 minutes. Order: the number of rows with xu_release_owed or xu_return_owed older than one hour, with an alert. Promotion cannot raise that alert, because it does not know which orders are cancelled and a completed order keeps its BOUND hold -> verify: metric tests
12. E2e: overlay with a high XU_CHECKIN_AMOUNT, so xu come through the API. Scenarios: 0 dong order, part xu over two shops, cancel, partial return, cash on delivery -> verify: the features are green on a feature env; docs-sync and FEATURES.yaml

**Proof.** Red first: the checkout page shows no xu. End to end in the browser: a buyer checks in, turns on 'Dùng xu', places an order of 0 dong, sees no payment page, cancels it and has the same balance again. An admin sees a seller with mostly xu-funded sales marked in the payout queue.

**Depends on.** K8f (no buyer may spend xu before every ending works); K7 (reward review); M3 (payout queue); K2 change B (pay pages)

**Touches.** apps/buyer/src/app/(checkout), features/{order,payment,account}, apps/admin payouts and vouchers pages, packages/web/contract, packages/web/template checkout, contexts/payment/payment (payout list fields), contexts/growth/promotion (liability numbers), contexts/ordering/order (metric; eligibility only if chosen), contracts/platform/{payment,promotion}/v1, infra/compose/services.yaml, monitoring, e2e, openspec

**Risks.** Without a cap, a farm can shop for free: 100 accounts that check in daily earn 20,000 dong a day, about 7.3 million a year. Money leaves only through a payout that an admin completes by hand, so a farm with its own shop is visible there; a farm that buys from honest shops is not stopped. A 0 dong order also counts as a verified purchase for reviews.

**Decisions**

- Limits stand where xu are earned and where money leaves, not on the order. This keeps the owner's choice of no cap.
- Existing brakes: 200 xu once per Vietnam day, the daily and lifetime caps on invites, K7 holds suspicious rewards, buying from oneself is refused (order/checkout.go:125-131), and the payout hold covers xu-funded income.
- The switch is all or nothing. The contract takes any amount, so a field for a part can be added later.
- Device, address and phone signals are not used. They need the DPO's answer first, as in K7.
- The switch starts turned off, so nobody spends xu without a choice.

**Waits for.** Before real buyers: a legal text for the xu programme and the tax treatment of platform-paid discounts. Real money must not flow before K8f is merged.

## F8. E2e steps wait for a condition, not for a time

Wave 19, size M, value low. Covers N-05.

**Goal.** No step sleeps for a fixed time to hope that the page is ready, and a check stops new sleeps.

**Final corrections**

- Moves to wave 19, after K8e.

**Steps**

1. Red check in e2e/unit: wait_for_timeout may appear only in src/core/base_page.py and the new tests/e2e/support/waits.py. The first PR carries a list of the files still open; the check fails when a file not on the list uses it, or when a listed file no longer does -> verify: red without the list, green with it
2. Sort every call by kind: page not hydrated, poll loop, action result, slow network, layout shift, or proof that nothing happens. Today there are 65 calls in 29 Python files, base_page.py included -> verify: the table is in the PR body and its count equals grep
3. waits.py holds two helpers: poll(world, check, limit) for loops that must keep the browser events running, and quiet_window(world, ms, reason) for proof that nothing happens. The reason is required -> verify: unit tests with a fake page
4. Hydration sleeps in the cart, checkout, orders, payment, seller and order lifecycle steps (for example d2_orders_steps.py:162, d2_checkout_steps.py:111 and d2_cart_steps.py:123): use BasePage.wait_until_interactive(locator), which exists for this -> verify: these groups are green three times in a row, because a wrong hydration wait fails at random
5. Poll loops (ai_events_support.py:86, search_attribution, rss, admin_eval_labeling and others) use poll(). Sleeps after an action wait for its result with expect(...) or expect_response, for example uif_pdp_steps.py:105, which sleeps 6 s after a click -> verify: each touched group is green once
6. Slow-network handlers (d1_common_steps.py:15, d1_discovery_steps.py:55, product_detail_steps.py:93) keep the route object and continue it from the step that has seen the pending state -> verify: the pending-state scenarios are green
7. Real quiet windows (tracking queue idle time, consent, layout shift) use quiet_window with one shared constant per cause -> verify: the open list is empty; grep shows each reason
8. Remove the bullet on fixed sleeps from `Known gaps` in e2e/README.md (line 248) and name the two helpers in rule 2 of e2e/AGENTS.md -> verify: read against the files

**Proof.** The unit check is red, then green. Every touched group passes on one feature env, the hydration groups three times in a row, and the PR body shows the run time before and after. Close with one full e2e run after the last PR.

**Depends on.** W8 step 1 (screenshots of failed steps help here); D4 and F7 (edit some of the same step files)

**Touches.** e2e/tests/e2e/step_definitions, e2e/tests/e2e/support, e2e/unit, e2e/README.md, e2e/AGENTS.md

**Risks.** Removing a sleep can show a real defect in the page that the sleep hid. Report it as a finding; do not put the sleep back. Many files change, so split the work by group: buyer orders and cart, product page and search, seller and admin, tracking.

**Decisions**

- Proof that nothing happens needs a time window, so quiet_window stays. The rule becomes `no sleep without a named reason`.
- time.sleep in loops that poll an API or a container is not part of this point; there are over 200 of them and they do not block a page.
- This replaces the D4 note that sleeps are only removed when a file is edited: the owner now asks for all points.
- Value is low: no failure at random is recorded against these sleeps. Build it last, or stop after the check and the hydration group.

## K5. Daily comparison with the payment provider

Not built now, size M, value low. Covers no single point.

**Goal.** Every day the provider's list of payments and refunds is compared with ours, so a missing or wrong amount is found. The first real adapter waits for a sandbox account.

**Final corrections**

- Not built now; waits for a merchant account. Remove it from the waves. When it is built it compares only money; orders of 0 dong and xu parts never appear at the provider.

**Steps**

1. OpenSpec change payment-reconciliation: port method Statement(day) and table reconciliation_items (K15 made one with this name; extend it) (day, kind MISSING_HERE|MISSING_THERE|AMOUNT|REFUND, provider transaction or refund id, ours, theirs, resolved_at, note), unique on day, kind and id -> verify: validate --strict, migration test
2. A job at 03:00 Vietnam time compares payments and refunds of the previous Vietnam day. Two replicas run it once (advisory lock). A re-run updates the open items of that day and keeps resolved ones. A payment that is missing here goes through ApplyProviderResult of K2, with the statement as proof -> verify: tests for each kind, a payment at 23:59 and 00:01 Vietnam time, and a second run changes nothing
3. Admin list and a resolve action with a note, audited, in the refund tab of K3; both in adminProcedures; a metric counts open items -> verify: rpc, policy and vitest tests
4. Go-live checklist in docs: account, keys in Vault, callback address, test payments of every kind, first daily comparison, K3 merged -> verify: docs-sync

**Proof.** Red first: a mock payment that exists only at the provider is never noticed after its attempt is closed. A Go test with Postgres writes such a payment into mock_provider_payments, runs the job and finds it settled, or unmatched when the order is cancelled. The clock cannot be moved in e2e, so e2e checks only that the admin list opens and refuses a seller.

**Depends on.** K2; K3; K6 (Vietnam day requirement)

**Touches.** contracts/platform/{payment,audit}/v1, contexts/payment/payment, edge/gateway policy, apps/admin, docs, openspec

**Risks.** Against the mock both lists come from one database, so the job proves its own logic, not a real provider's file format. It can be built last without harm.

**Decisions**

- No adapter is written from documents alone: signing order, time zone and answer codes cannot be proven without a sandbox, and the text would be old before launch.
- When the account exists: one provider first, under internal/payment/provider/<name>, chosen by its credentials and not by an enable flag. Half-filled credentials stop the start; no credentials and no mock leave cash on delivery only. It must pass the contract suite of K2.
- VNPay is the suggested first provider, because one contract covers cards, bank apps and QR, which are our bank and card methods. Nothing before that point depends on the choice.
- PAYMENT_METHOD_MOCK_* is renamed together with that adapter, not before: until then the methods really are mock.

**Waits for.** The real adapter needs: a sandbox account that only the owner can open (business papers for live use), its keys in the secret index, a public HTTPS address for the callback, and a legal check of refund terms. With the sandbox keys it is one more M package.

## P6. Magic Listing reads the product photo through a model that accepts images

Not built now, size M, value low. Covers P2-Q15.

**Goal.** The path from the seller's photo to a suggestion exists, is safe and is tested with the fake provider. The rules version stays the default and never claims to have seen the photo.

**Corrections**

- Start after F9 and C5. Also set the internal storage address for ai in GitOps, or record it as local-only with a reason, so that the config agreement test stays green.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. OpenSpec change magic-listing-photo: deltas for the AI specs that name Magic Listing, ai-access-control and ui-seller -> verify: openspec validate --strict
2. contracts: add photo_used to MagicListingResponse and state that image_url must be an image of the listing-images bucket -> verify: buf lint
3. AI service: a small image loader that takes only the object key and reads it from one configured internal address. No redirects, the 10 MB limit of T6, a pixel limit, JPEG, PNG or WebP by content, and a short time limit. The field image_url exists today and is ignored (schemas.py, listing.py) -> verify: pytest: another host, an internal address, a path that leaves the bucket, a redirect, a large file, a huge pixel size and a text file are all refused without a request to a foreign host
4. Remove photo metadata such as the GPS position before the image goes to a provider. Name Pillow as a direct dependency of the ai extra: today it is present only through llama-index-core (uv.lock:1249), which T8 removes with RAG -> verify: pytest with a photo that has a position; the image builds after T8
5. New setting MAGIC_LISTING_BACKEND with mock as default and llm_router as the other value, the same pattern as COPILOT_BACKEND (ai_assistant/factory.py). The model call goes through runtime.build_llm_instance, with the quota and the trace mask of T7. The image bytes never go into a trace or a log -> verify: pytest: mock makes no model call and sets photo_used to false; the trace of a photo call holds no image data
6. Accept only a fixed JSON answer: title, description, a category from the real list, tags. Limit lengths. Text inside the photo is data, never an instruction. The price still comes from P5. Any failure falls back to the rules answer -> verify: pytest for bad JSON, an unknown category, a long title, a timeout, and a photo that asks for a price
7. e2e/fakes/llm_fake: accept a message with an image and give a fixed answer that depends on the image bytes -> verify: tests of the fake
8. apps/seller: ListingForm passes the first uploaded image; the card says 'Đã đọc ảnh' only when photo_used is true -> verify: vitest for true and false

**Proof.** Red first: a request with an image never reaches the provider today. End to end with the router backend and the fake: two different photos with the same title give two different suggestions, and a broken photo gives the rules suggestion. With the default backend the screen does not mention the photo.

**Depends on.** P5; T6; T7; T8

**Touches.** contracts/platform/ai/v1/ai.proto, contexts/ai/ai/app/modules/business/ai_assistant, contexts/ai/ai/app/core/config, contexts/ai/ai/pyproject.toml, apps/seller/src/features/listing, infra/compose/services.yaml, e2e/fakes/llm_fake, e2e/tests/e2e/features/ai, openspec/specs

**Risks.** The fake proves the path, not the quality. A photo can show people or documents, so sending it to an outside provider belongs on the DPO list.

**Decisions**

- Build the path now with the fake provider: the owner asked for every point, and safety and fallback can be proven without a model. It is the last AI item in the order, because sellers see no change until a model exists.
- Mock stays the default and all model calls go through the ai unit.
- The model does not suggest a price.
- The seller still applies each field by hand, as today.

**Waits for.** A model that reads images, reachable through the ai unit, with a budget; about 30 real product photos with the right category to judge the answers; and the DPO's answer on sending photos to that provider.

## P7. Email reminders: consent, unsubscribe and the abandoned cart

Not built now, size L, value low. Covers P2-Q36.

**Goal.** A buyer who asked for reminder emails gets at most a few of them, can stop them without a login, and nobody else ever gets one.

**Corrections**

- Remove the buf.yaml entry left by K8. Add the reminder consent and its wording to the document of C8. Check that referral ignores CartAbandoned.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. Three OpenSpec changes that merge alone, in this order: reminder-consent (identity, buyer page), cart-reminder (order, notification in-app message), reminder-mail (notification mail path) -> verify: openspec validate --strict and cross_change_check
2. identity contract: consent purpose EMAIL_REMINDERS; service-only AccountMailService.IssueReminderMail(user_id) that returns the address and an unsubscribe token; public AuthService.UnsubscribeReminders(token) -> verify: buf; tests that a user principal is refused on the service-only call
3. IssueReminderMail gives an address only for an active account with a verified email whose latest EMAIL_REMINDERS record is granted. It uses the scope identity.mail from T1. Store only the hash of the token in a new table mail_unsubscribe_tokens with a life of 60 days, purged by the SessionSweeper and deleted by EraseOne -> verify: Postgres test for each refusal; a withdrawal just before sending stops the mail
4. UnsubscribeReminders writes a consent record granted=false with source unsubscribe_link. It works twice, needs no login, and answers the same for an unknown token -> verify: rpc and edge tests; the consent history shows the record
5. order: table cart_reminders(user_id PK, cart_updated_at, sent_at). A sweep every 10 minutes finds carts whose newest cart_items.updated_at is 24 to 72 hours old, with no order since and no cart reminder in the last 7 days. In one transaction it writes the row and the event CartAbandoned{user_id, item_count} to the order outbox. No product names. The user erasure deletes the row -> verify: Postgres tests with a fixed clock: 23 h, 25 h, 73 h, bought, changed again, two sweepers at once, erased
6. notification, in-app: the order consumer handles CartAbandoned and writes one notification of type PROMOTION. That type is on by default and no screen shows it (prefs.go defaultEnabledTypes, NotificationPrefsForm.tsx TYPE_ROWS), so add the row 'Khuyến mãi và nhắc nhở' to the settings form in the same change -> verify: a buyer who turned it off gets nothing; vitest for the row
7. notification, mail queue: table reminder_mails(id, user_id, kind, dedupe_key UNIQUE, send_after, sent_at). A worker sets sent_at before it calls identity and the Sender, so a crash loses a reminder instead of sending two. At most 3 reminder mails per user in 7 days. Cart mails go out only from 08:00 to 21:00 Vietnam time; later ones get a send_after of the next morning -> verify: tests for replay, the cap, the night, two workers, and a failed identity call
8. Mail text through the Sender and templates of T1: a Vietnamese text with the number of items, a link to the cart and a link to /unsubscribe with the token in the URL fragment. No user-supplied text -> verify: template test
9. apps/buyer: a checkbox 'Nhận email nhắc nhở', off by default, on the notification settings. It records consent through PrivacyService and says when no verified email exists. The page /unsubscribe confirms with a button, because mail scanners open links -> verify: vitest, including that the token reaches no beacon and that the cookie banner never grants this purpose
10. Erasure and export cover the new tables; update units.yaml, CONTEXT_MAP and the READMEs -> verify: erasure tests, repo_doctor

**Proof.** Red first: the cart sweep test and the refusal tests of IssueReminderMail. End to end with the mock sender: a buyer with a verified email opts in and fills a cart through the API; a short test interval makes it due; one row appears in mock_mails. After unsubscribe, the next one does not come. A second buyer without opt-in gets the in-app notification and no mail. The logs hold no address, token or raw user id.

**Depends on.** T1; T2; T3; W3; M6; M7; M8

**Touches.** contracts/platform/{identity,order}/v1, contexts/identity/identity, contexts/ordering/order, contexts/messaging/notification, edge/gateway/internal/edge/auth.go, apps/buyer/src/{app,features/notification}, infra/compose/services.yaml, units.yaml, docs/architecture/CONTEXT_MAP.md, e2e/, openspec/specs

**Risks.** The 24-hour wait and the sweep interval must be settings, or e2e cannot run. The payment, notification, analytics and search consumers of order.events were checked and ignore an unknown type; check referral too. The consent wording needs the DPO and legal.

**Decisions**

- Build the cart first, then the flash sale (P8). The backlog names all three reminders, so this order needs no question.
- A separate consent purpose. The marketing choice in the cookie banner speaks about measuring ads, so it must not allow emails.
- One call checks consent and returns the address, so no code can send without the check.
- At most once, not at least once: a lost reminder is better than a double one.
- The in-app reminder needs no email consent, but the buyer must be able to turn it off.

**Waits for.** Real delivery needs a mail provider account, a sending domain with SPF, DKIM and DMARC records, the one-click unsubscribe header that mail providers ask for, and the approved consent text. Until then only the mock sender runs.

## P8. Flash-sale reminder

Not built now, size M, value low. Covers P2-Q36.

**Goal.** A buyer can ask to be reminded shortly before a flash sale starts, and gets the reminder before the start.

**Corrections**

- Add notification to the callers of promotion in units.yaml and in the exact allowFrom lists of C2.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. OpenSpec change flash-sale-reminder: deltas for promotion, notification, the buyer screens and erasure -> verify: openspec validate --strict
2. promotion: public ListUpcomingCampaigns(page) for scheduled campaigns that start within 48 hours, with listing and start time but without the sale price, and empty while the flash sale is disabled. ListActive returns only started campaigns today (store/flashsale.go:143-152) and ListCampaigns is admin only -> verify: rpc tests: cancelled, active and far-away campaigns are missing; the price is empty
3. promotion: service-only GetCampaignStarts(ids) that returns status and start time, so notification can also see a cancelled or moved campaign -> verify: a user principal is refused; unknown ids are left out
4. notification: table flash_sale_reminders(user_id, campaign_id, remind_at, sent_at), unique per user and campaign, with RPCs to set, remove and list own reminders, at most 50 open ones per user. Setting one reads the campaign from promotion, so the start time never comes from the browser -> verify: tests for an unknown, a started and a cancelled campaign and the limit
5. notification: a sweep each minute. It first refreshes the start times of all open reminders with batched calls, because UpdateCampaign can also move a start forward. It then claims rows due 15 minutes before the start with SKIP LOCKED and sends. A cancelled sale drops the reminder; a sale that already started sends nothing -> verify: tests with a fixed clock: moved earlier, moved later, cancelled, promotion down, two workers at once
6. Send one in-app notification, and one mail through the queue of P7 when the buyer has the email consent. This mail ignores the night rule and the weekly cap of P7, because the buyer asked for this sale and many sales start at midnight -> verify: a sale at 00:00 sends its mail at 23:45
7. apps/buyer: a 'Sắp diễn ra' block with the button 'Nhắc tôi' next to the flash sale -> verify: vitest for guest, set, unset and error
8. Extend user erasure and export in notification, and update units.yaml and CONTEXT_MAP (notification calls promotion) -> verify: erasure tests, repo_doctor

**Proof.** Red first: the due-reminder sweep test. End to end: an admin creates a campaign that starts soon, a buyer presses 'Nhắc tôi', and one in-app notification and one mock mail arrive before the start. After a cancel, none arrives.

**Depends on.** P7; M7

**Touches.** contracts/platform/{promotion,notification}/v1, contexts/growth/promotion, contexts/messaging/notification, edge/gateway/internal/edge, apps/buyer/src/features, infra/compose/services.yaml, units.yaml, docs/architecture/CONTEXT_MAP.md, e2e/, openspec/specs

**Risks.** Notification calls promotion for the first time. If promotion is down, reminders wait, and one that is still unsent at the start is dropped.

**Decisions**

- The buyer asks for each flash sale. No guess from favourites.
- Notification asks promotion with a call. M7 deletes promotion's outbox, and one reader does not justify bringing it back.
- The email part needs the consent of P7; the in-app part does not.

**Waits for.** Real email waits for the same items as P7.

## P12. Search ranking: training data and an offline check, no learned model yet

Not built now, size M, value low. Covers P2-Q26.

**Goal.** When real searches exist, one command says whether there is enough data and how other simple orders compare with the order that was shown.

**Corrections**

- Name the item_popularity version that P4 leaves. Add P4 to the dependencies.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. OpenSpec change search-ranking-dataset: deltas for governed-datasets and search-attribution -> verify: openspec validate --strict
2. Check the input first: search impressions, clicks and cart adds must carry placement search_results, impression_id (the request id of the search), position and model version. SearchBlocks.tsx and ListingGrid.tsx send them today. The position starts again at 1 on every page, and each page has its own id, so one page is one list -> verify: a test from the browser payload to the exported row for page 1 and page 2
3. featurestore registry: dataset search_rank_training@v1, like rank_training_v2.sql but only for placement_id search_results, with the same consent rule and the model version. Leave out search_query, because it can hold personal data -> verify: pytest: other placements, refused consent and rows without an id are missing; the label is 2 for a cart add, 1 for a click, 0 for none
4. recsys: command search-eval that reads the dataset, splits by time, and compares the shown order with popularity and average rating from the item_popularity snapshots. It reuses the position weights and the ranking score in ranker/training.py and ranker/gbdt.py. No 'newest' order: no feature snapshot holds the creation date -> verify: pytest on a small made-up table where the best order is known by hand
5. The command first prints a verdict: searches with a click, days covered, distinct listings. Below 1,000 searches with a click or 14 days it reports 'not enough data' and no comparison -> verify: pytest at 999 and 1,000
6. Write the result as one report file that says clicks favour the order that was shown, so a better score is a reason to test, not proof. Nothing is registered, promoted or served -> verify: test that the model registry is not called

**Proof.** Red first: the dataset test. End to end: post search impressions and clicks through the tracking API with consent, run the export, the dataset job and search-eval, and get 'not enough data' with the right counts.

**Depends on.** T4; P11; P3; M5

**Touches.** contexts/ai/featurestore/registry, contexts/ai/recsys/recsys, contexts/ai/recsys/README.md, apps/buyer/src/features/{search,tracking} (tests), e2e/tests/e2e/features/{featurestore,search}, openspec/specs

**Risks.** This is preparation. It gives the owner no visible benefit before real traffic. Clicks from tests or seeds must never be read as evidence. The thresholds are a first guess. Seen on the way, not fixed here: rank_training@v2 has no placement filter, so search impressions also train the recommendation ranker.

**Decisions**

- Do not train on generated clicks. The model would only learn the generator, and the result would look like proof.
- Do not log text and vector scores per hit yet. It costs storage in every search and has no reader.
- No serving change and no switch in search.
- Build it last in this group.

**Waits for.** Real buyers who search and allow personalisation, at least 1,000 searches with a click over 14 days. Then: log the scores of each hit, train the ranker on them, serve it behind the existing experiment arms and compare it with real traffic. A real embedding model should come first, because the local one is a stand-in.

## P13. Mobile trial: login, session refresh and one listing page

Not built now, size M, value low. Covers N-01.

**Goal.** The owner learns what a mobile app would cost and which shared packages work on a phone. The result is a short decision record, not an app.

**Corrections**

- Use Expo in the iOS Simulator as the default, without asking. The decision record compares it with an installable website in words only.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. Write the questions and the limit into the OpenSpec change mobile-trial before any code. The limit is scope: three screens, no fourth. Questions: does packages/web/contract run unchanged on the phone engine; do plain gateway calls work; does a rotated refresh token survive a killed app; do price and Vietnam time show correctly; what is missing for chat push -> verify: each question has a yes or no test
2. Create experiments/mobile-trial with its own package.json and lockfile, outside the npm workspaces in the root package.json, so web installs, gates and the weak machine do not pay for it -> verify: npm ci at the root installs nothing new; units.py --check and repo_doctor accept the folder
3. Login over AuthService.Login to the gateway. Keep the access token in memory and the refresh token in the phone's secure storage; never log either -> verify: run against the local stack in the iOS Simulator with a user created through the API
4. Refresh over AuthService.RefreshSession with one running refresh at a time, and store the new token before using it -> verify: unit test: five parallel expired calls make one refresh; by hand: kill the app during a refresh and note what happens
5. One listing page over GetListing: photo, title, price and stock, with shared formatting where it can be imported and colours from packages/web/tokens -> verify: a screenshot next to the web page of the same listing
6. Log out and check that the revoked session is refused -> verify: the next call returns unauthenticated
7. Write an FE decision record with the answers, the size of a first real version, and a recommendation: go, installable web instead, or stop. Then delete the folder, unless the record says go -> verify: every question has an answer with evidence

**Proof.** A recorded run in the iOS Simulator: login, listing page, wait for the token to expire, listing page again, log out, refused call. The decision record answers all questions. The web gates and the root install are unchanged.

**Depends on.** D6

**Touches.** experiments/mobile-trial (new), docs/frontend/adr, tools/asdlc (only if a gate rejects the folder)

**Risks.** The toolchain is large for this machine; run it with only the needed services up. A trial can grow into an app, so the three-screen limit counts. Nobody will maintain the code, so it must not be imported anywhere.

**Decisions**

- Outside the workspaces and without gates, because the code is meant to be thrown away.
- iOS Simulator only. No store account, no signing, no push notifications.
- No screen is shared with the web. Only contract types, formatting and tokens are.
- No gateway or contract change in the trial. A needed change is a finding for the record.

**Waits for.** A real app needs the owner's go decision, developer accounts for the stores, real devices, and a plan for push notifications.

## P14. Check-in reminder

Not built now, size M, value low. Covers P2-Q36.

**Goal.** A buyer with a check-in streak is told on the same day, before the streak breaks.

**Corrections**

- Redesign for the coin account in promotion. Remove the event, the outbox row, the consumer group, the DLQ topic and the UTC fix. Promotion gets one service-only call that lists accounts with a streak of at least 3 and no check-in today, in pages. Notification sweeps from 19:00 to 21:00 Vietnam time, writes one row per user and day so that nobody gets two, and sends the in-app message and, with consent, the mail. E2e can then prove delivery only with a store-level streak, so the streak rule stays in Postgres tests.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. OpenSpec change check-in-reminder: deltas for engagement, notification and the topic list -> verify: openspec validate --strict
2. engagement: the check-in day is a UTC day today (internal/rpc/loyalty.go:18), so it changes at 07:00 in Vietnam. Use one function for the Vietnam day in CheckIn and in the sweep -> verify: red test: check-ins at 23:30 and 00:30 Vietnam time count as two days
3. engagement: a sweep every 10 minutes that acts only from 19:00 to 21:00 Vietnam time. It reads loyalty_accounts with a streak of at least 3 and last_checkin yesterday, and enqueues StreakAtRisk{user_id, streak, day} with an event id fixed per user and day -> verify: Postgres test: a second run the same day adds no event; a user who checked in today gets none
4. notification: a new consumer group for engagement.events that handles StreakAtRisk only, with its own DLQ topic in topics.txt and redpanda.yaml. It sends one in-app message of type PROMOTION and, with the consent of P7, one mail inside the weekly cap -> verify: consumer tests, a disabled preference, and the topic agreement test
5. Analytics reads the same topic: check that it skips the new type -> verify: test that StreakAtRisk is acknowledged and not dead-lettered
6. Update units.yaml and CONTEXT_MAP (notification reads engagement.events) -> verify: repo_doctor

**Proof.** Red first: the Vietnam-day test and the sweep test. End to end: publish one StreakAtRisk record and see one in-app notification, one mock mail for a buyer with consent, and none for a buyer who turned the type off.

**Depends on.** P7; D5; the package that settles P2-Q30 (what coins are for)

**Touches.** contracts/platform/engagement/v1, contexts/community/engagement, contexts/messaging/notification, infra/compose/topics.txt, infra/gitops/platform/infra/redpanda.yaml, units.yaml, docs/architecture/CONTEXT_MAP.md, e2e/, openspec/specs

**Risks.** Coins cannot be spent today, so an earlier build would remind people to collect something without use. E2e cannot create a 3-day streak through the API, because CheckIn accepts only today: the streak rule is proven in Postgres tests and only the delivery in e2e.

**Decisions**

- Its own package, so P8 does not wait for the coin decision.
- Built only after coins have a use. If coins are removed, this package is dropped.
- No reminder for streaks below 3 days.

**Waits for.** Xu at checkout (K8e) and the same items as P7.

## K14. Automatic identity check behind a provider port, with a mock provider

Not built now, size M, value low. Covers P2-Q28.

**Goal.** Each KYC submission is also checked by a provider adapter. The reviewer sees the result and still decides. Connecting a real vendor later is one adapter.

**Final corrections**

- Not built now; keep the design with what each waits for. P7 no longer removes a buf.yaml entry. P12 reads the item_popularity version that P3 leaves; remove P4 from its dependencies. P14 must read the streak from xu_accounts in promotion; its condition 'xu have a use' is met after K8e.

**Steps**

1. OpenSpec change kyc-provider-check: deltas on verification-runtime, kyc-documents, admin-kyc-queue-ui and seller-kyc-ui -> verify: validate --strict
2. Port in contexts/identity/verification: Check(submission id, doc type, document readers) gives {outcome PASS|FAIL|UNSURE, reason codes from a closed set, provider_ref}. The objects package has only presign, Stat and Delete, so add a bounded Get to Minio and its fake. MOCK_DATA gets the known adapter ekyc-provider. Without an adapter no check runs and the screen says so, which is today's behaviour -> verify: config tests, strict environments refuse the mock
3. Migration kyc_checks(submission_id, status WAITING|RUNNING|DONE|ERROR, outcome, reason_codes, provider, provider_ref, documents_etag, tries, next_try_at, finished_at). SubmitDocuments inserts WAITING in its own transaction when an adapter is active -> verify: store test
4. Worker with FOR UPDATE SKIP LOCKED, a lease so that a crashed RUNNING row is taken again, a timeout and growing waits; after 5 tries ERROR. A submission that was superseded or already reviewed is skipped. It compares the ETags that T6 stores, so the checked file is the submitted one -> verify: tests for a crash, two replicas, a superseded submission and a changed document
5. The mock adapter decides by the SHA-256 of the file: fixed drawn test images in test-data give PASS, FAIL and UNSURE; every other file gives UNSURE -> verify: contract suite for adapters
6. KycSubmission in the admin list gains check_status, check_outcome, check_reasons and check_provider. KycQueueView shows them; approving after FAIL asks for a second confirmation. The seller sees nothing new -> verify: vitest, rpc test that only an admin gets the fields
7. UserErased and the 90-day retention sweep delete the check rows. Logs carry the outcome and the submission id only -> verify: erasure and retention tests

**Proof.** Red first: a submission has no check result. End to end: a seller uploads the FAIL test image; the admin queue shows the failed check with its reason; the admin rejects it. With the provider unavailable the submission stays reviewable by hand.

**Depends on.** T6 (document ETag and the next migration number)

**Touches.** contracts/platform/verification/v1, contexts/identity/verification, apps/admin KYC queue, infra/compose/services.yaml, e2e and test-data, openspec

**Risks.** Without a vendor the mock result says nothing about a real document, so the value today is only the prepared seam. A real vendor may answer by callback or want its own upload, and the port may then change. Reviewers could trust a mock result; the screen names the provider as 'mô phỏng'. Build it last.

**Decisions**

- The result advises and never decides. Automatic approval can come after a vendor's error rate is known.
- No name, number or face data from the document is stored, only the outcome.
- The payout gate keeps reading VERIFIED; nothing changes there.

**Waits for.** A vendor contract and test account, the DPO's agreement to send identity documents to a third party with a consent text for sellers, and the vendor's face check, which needs its own capture screen.

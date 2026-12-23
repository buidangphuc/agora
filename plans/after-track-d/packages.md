# Work packages

Details for [plan.md](plan.md). Where "Corrections" differ from the goal, steps or dependencies of a package, the corrections win: they come from the cross-check of all packages.
Ids in "Covers" refer to the review report named in plan.md, section 5. "Snapshot" paths are paths before Track D.

## D1. One BACKLOG.md, finished plan folders deleted

Wave 1, size M, approved. Covers P1-55, P2-Q38, P2-TD-CONTRA.

**Goal.** Every live point is on one line in the root BACKLOG.md. plans/ holds only _template and the active plan. No gate, test, skill or spec depends on a finished plan folder.

**Corrections**

- 2026-12-24: fix/leftovers-all archives order-hold-recovery and changes test_unit_move.py to bring its own open change, so step 3 must be reread.
- Besides PARK and EXTERNAL points, BACKLOG.md must take the open code points that no package covers: S-09, S-13, S-24, C-14, P1-20, P1-50, P2-AN-HARDEN, P2-AN-LONG, X-17, X-18 and X-41. Also park with a trigger: S-08 live push, C-15 anonymous ad clicks, P2-Q15 photo listing and P2-Q30 coins. Check C-06 and P2-TD-UNPROVEN against the merged track D before listing them. Compare the ids with all rows of the report, not only with the park lists.

**Steps**

1. Keep the old review safe first: `git tag archive/pm-review-2026-10 1538115c`. The commit is on no branch, and it holds six files (BACKLOG.md plus the five evidence files ai-data, buyer-journey, growth-retention, seller-success, trust-ops) -> verify: `git ls-tree -r archive/pm-review-2026-10 plans/pm-review-2026-10` lists six files
2. Red test, then fix, in tools/asdlc/spec_job.sh: `slices` comes from `git diff --name-only`, which includes deleted files, and the loop has no existence check (the changes loop has one). Add `[ -f "$s" ] || continue`. The test repo in test_ci_local.py has only a proto file, so the case must also copy units.yaml, unit_path.sh, units.py, spec_job.sh and cross_change_check.py -> verify: the case that deletes a slices.yaml is red before and green after
3. In tools/asdlc/tests/test_unit_move.py replace only the constant SLICES (plans/q10-order-lifecycle/slices.yaml): the test writes a one-slice plans/x/slices.yaml into its scratch tree. OPEN_CHANGE stays, because order-hold-recovery is under openspec/changes and the checkers also find it in the archive -> verify: the test is green with plans/ reduced to _template, and test_every_tool_fails_when_the_map_does_not_follow_the_move still passes
4. Inline what specs and docs read from plans: the four safe_answer texts of plans/llm-eval-platform/interfaces.md:54-58 go into openspec/specs/ai-assistant-guard/spec.md (line 113), compared with the defaults in contexts/ai/ai/app/core/config/ai.py; drop the plan link in contexts/ai/eval/README.md:9; point docs/frontend/adr/FE-0009 and FE-0010 at their archived changes; remove the plans/mlops line from docs/agents/project.md (Hot paths) -> verify: `git grep -nE 'plans/[a-z0-9]' -- ':!plans' ':!openspec/changes/archive' ':!metrics'` leaves only plans/<id>, the test fixtures plans/x and the seller route src/app/seller/plans
5. Write BACKLOG.md as one table with four columns: id, point, owner, trigger. One line per live point, no checkbox, no history, no done item. Sources: every PARK and EXTERNAL disposition of the four clusters, items of the old backlog with no plan (Q25, Q29, Q30, Q33, Q36), open human and DPO items of the 20 LOCK.md files, the four legal questions of plans/ai-first/DECISIONS.md, and plan.md section 5 -> verify: a throwaway script compares the table with the parked and external ids of all four clusters: no missing id, no duplicate id, no empty owner or trigger
6. Delete every plan folder except _template and the active plan (ai-first, mlops with the finetune-openspec that Track D put there, context-layout, go-sdk-migration, agora-next and adhoc included); delete openspec/ARCHIVE-STATUS.md and its mention in docs/ONBOARDING.md:40. Four deleted files match the auth routing globs (names with principal, scope and login), so lower routed_files.auth in tools/asdlc/floor.yaml with `units.py --update-floor` in the same commit -> verify: `ci_local.sh specs features repo tests-asdlc` is green on the committed branch; the floor diff shows only auth minus 4
7. State the rule once in docs/agents/project.md (Tracker): a finished initiative moves its live points to BACKLOG.md and deletes its folder; README Known gaps hold only limits of current behaviour. Point to that rule from step 5 of docs-sync and the last step of initiative-build -> verify: no other text defines a list of open work

**Proof.** Red test: a deleted slices.yaml makes spec_job.sh exit 1 today. End to end: on a fresh clone of the branch, `ci_local.sh specs features repo tests-asdlc` is green with only plans/_template and the active plan present.

**Depends on.** Track D merged

**Touches.** BACKLOG.md, plans/**, openspec/ARCHIVE-STATUS.md, openspec/specs/ai-assistant-guard/spec.md, tools/asdlc/spec_job.sh, tools/asdlc/floor.yaml, tools/asdlc/tests/test_ci_local.py, tools/asdlc/tests/test_unit_move.py, docs/ONBOARDING.md, docs/agents/project.md, docs/frontend/adr/, contexts/ai/eval/README.md, .claude/skills/{docs-sync,initiative-build}/SKILL.md

**Risks.** A live point is lost with a deleted folder: the id comparison over all four clusters is the guard, and git history keeps the files. The guard hook may block a recursive delete; then the owner runs the exact command. 78 files of archived changes still cite plans/, which is accepted as history. The tag is local until the owner pushes it.

**Decisions**

- validate_plan.py needs no change: Track D makes the repo job validate only plans a branch touches, and the loop already skips a folder without slices.yaml
- validate_plan.py, cross_change_check.py and plans/_template stay, because the initiative skills use them for new work
- BACKLOG.md has no lint: a script cannot check whether its points are still true
- The table has no evidence column, because paths go stale; a point names a file only when it cannot be found otherwise
- plans/mlops/finetune-openspec is deleted, not archived: git history holds it, and the archive gate would demand FEATURES entries for changes older than that rule
- The dead referral button, also part of Q38, is removed in D4 and the HS256 line in D2

## M1. Every approved return ends: system refund after 3 days, and a recorded end for cash on delivery

Wave 1, size M, approved. Covers P1-03, P1-04.

**Goal.** An APPROVED return on an online-paid order is refunded by the system 3 days after approval if the seller does nothing. An APPROVED cash-on-delivery return can be closed as refunded outside the system, and it no longer blocks the buyer's account deletion.

**Steps**

1. OpenSpec change return-endings: deltas on return-refund-settlement (today only the seller or an admin may refund, and a COD return must stay APPROVED), order-receipt-completion (its settings requirement lists the lifecycle durations), order-user-obligations, order-listing-sales, order-dispute-refund, seller-return-refund-ui, ui-orders -> verify: openspec validate --strict and every scenario names a real test
2. contracts order.proto: ReturnStatus RETURN_STATUS_SETTLED_OUTSIDE = 5 and OrderReturn.auto_refund_at, set only while APPROVED on an online-paid order. Update the descriptor tests that pin the order enums and messages (snapshot platform-core/packages/proto/platform/order/v1/lifecycle_compat_test.go) -> verify: contract tests, buf lint
3. New order migration: order_returns.auto_refund_at and a partial index WHERE status = 2. In both writes that reach APPROVED, PostgresReturnRepository.TransitionReturn and ReapproveReturn (snapshot team-order/internal/store/return.go), stamp now() + RETURN_AUTO_REFUND_AFTER only when the order has paid_at; every move out of APPROVED clears it. Same in internal/store/fake/return.go -> verify: store test for both paths, a COD return stays NULL, and a repeated approval after REJECTED gets a new deadline
4. config Lifecycle gets RETURN_AUTO_REFUND_AFTER, default 72h, strict like RETURN_AUTO_APPROVE_AFTER (snapshot team-order/internal/config/config.go:75-97); README table and .env.example. In the e2e overlay (snapshot platform-e2e/compose/standing.yaml:63-73, auto-approve is 30s there) set 90s, so scenarios that approve and then refund, reject or assert APPROVED are not overtaken by the sweep -> verify: config test, and the existing return e2e features stay green with the overlay
5. Transition table: APPROVED -> REFUNDED also for ActorSystem; APPROVED -> SETTLED_OUTSIDE for ActorSeller, which also covers an admin; add the name to returnStatusNames -> verify: return_transitions_test table
6. ReturnRepository.ListAutoRefundable (status APPROVED, auto_refund_at <= now, order paid_at NOT NULL, limit 100) and OrderService.AutoRefundReturns, called in SweepLifecycle after AutoApproveReturns. It calls TransitionReturn(APPROVED -> REFUNDED), which already commits the ReturnRefunded outbox row and the sales reversal in one transaction. ErrReturnStatusConflict means another caller won: skip -> verify: Postgres test, 8 concurrent sweeps plus a seller refund and a seller reject leave one winner and at most one ReturnRefunded row
7. UpdateReturnStatus: SETTLED_OUTSIDE only when order.PaidAt is nil; REFUNDED on COD stays refused. No ReturnRefunded event for SETTLED_OUTSIDE. The admin path is already audited as return.admin_status_update with to_status -> verify: rpc tests for paid and COD orders, no outbox row, one audit event for an admin
8. Sales count: treat SETTLED_OUTSIDE like REFUNDED when comparing returned value with goods value in TransitionReturn, with the order row locked in both cases. If the COD sale is not counted yet (settled before completion), insert its listing_sales_orders rows as 'reversed'; the later writeCompleted uses ON CONFLICT DO NOTHING and then does not count it -> verify: store tests, settle after and before completion both end at sold_count 0, and a partial settlement leaves the count
9. UserObligations (snapshot team-order/internal/store/user_erasure.go:14-21): SETTLED_OUTSIDE is closed for both sides. For the buyer, an APPROVED return on an order without paid_at does not count, so a silent seller cannot block the buyer's deletion; for the seller it still counts -> verify: red store test, buyer 0 and seller 1 for the same APPROVED COD return
10. DisputeHandler.apply treats SETTLED_OUTSIDE as closed, like REFUNDED (snapshot team-order/internal/events/dispute.go) -> verify: dispute test, no transition and event acknowledged
11. Web: getReturnStatusText in the shared contract package (snapshot fe-platform/packages/contract/src/views/orders.ts:212, its default is 'Chưa xác định') and mapReturn gain the new status and date; both OrderStatusBadge maps. apps/seller returnActions (snapshot domain/returnRefund.ts), SellerReturns and the server action: show the auto-refund date and replace the COD note with 'Đã hoàn tiền ngoài hệ thống'. apps/buyer return view: date and label -> verify: vitest for the package and both apps, tsc

**Proof.** Red first: service and Postgres store test 'approved online return whose deadline passed is REFUNDED by SweepLifecycle' fails today because no such pass exists. End to end: extend return_refund_settlement.feature. A buyer returns part of a paid order, the seller approves and does nothing, the overlay deadline passes; the payment has one RETURN refund, the seller has one REFUND_DEDUCTION and the buyer one notification. Second scenario: a settled COD return no longer appears in GetUserObligations.open_returns of either party.

**Depends on.** Track D merged

**Touches.** contracts/platform/order/v1/order.proto and its descriptor tests, contexts/ordering/order/internal/{order,store,rpc,events,config}, contexts/ordering/order migrations, packages/web/contract, apps/seller/src/features/{seller,order}, apps/buyer/src/features/order, e2e/ (overlay and return features), openspec/

**Risks.** RefundPayment is a separate refund channel: a seller who calls that API by hand for a return and leaves it APPROVED also gets the automatic refund. team-payment clamps to what is left, so the total never exceeds what the buyer paid, but a partial return could be paid twice. No screen calls RefundPayment today, only the gateway route and e2e. Any e2e scenario that needs an APPROVED return for longer than the overlay deadline must use a COD order. A seller can mark a COD return as settled without paying; this package only records the claim and shows it to the buyer, and M8 adds the buyer's objection and the admin review.

**Decisions**

- The deadline is a stored column, not updated_at + 3 days, because other writes may touch updated_at and the UI shows the date.
- A silent seller costs the buyer at most 3 days to approve plus 3 days to refund.
- The refund is never blocked by the seller's balance; the ledger may go negative, as ApplyRefund already allows. M3 and M4 deal with the debt.
- Disputes: in this package only a REJECTED return can be escalated (CanEscalate), so an APPROVED return is never under a dispute tied to it; M8 adds SETTLED_OUTSIDE. A dispute without return_id does not pause the refund. A buyer-favour ruling refunds at once; if it stops between re-approval and refund, this sweep finishes it.
- If a return is rejected and approved again between the list and the write, the refund may come before the new deadline. Only a buyer-favour ruling can re-approve, and that refunds anyway.
- The seller may still move APPROVED to REJECTED before the deadline; the buyer can then escalate. Not changed here.
- SETTLED_OUTSIDE is the owner's decision of 2026-12-23: the seller records the refund made outside the system. No event and no money entry, because the system did not move money.
- The duration is a setting like its siblings, not an enable flag.

## T4. Recsys trains only on consented events and visible reviews

Wave 1, size M, approved. Covers P1-01, P1-02, X-23.

**Goal.** No event, favourite, follow or order of a buyer without personalisation consent reaches any per-user training input or online feature, and hidden reviews stop counting.

**Corrections**

- Remove the coordination note with the money package: M5 lands later and only adds a PAID filter in inputs.py, so no further view version is needed.

**Steps**

1. OpenSpec change `recsys-consented-inputs`: deltas for recommendations (extend `Training interactions exclude events without personalisation consent` to per-user views), governed-datasets, feature-materialization (required views and row-drop rule), gbdt-ranking-training, hidden-review-exclusion (replace `Locked definitions are not edited`) and ml-stores-erasure -> verify: validate --strict
2. contexts/ai/featurestore/registry: add user_activity@v3 and user_preferences@v2 with the `cons` rule of als_interactions_v3.sql: consent_personalization true, consent_version above 0, and after the user's latest denial. In user_activity apply it to events, to favourites and follows from `facts`, and to paid_orders_30d from `orders`; a user with no consented event gets no row. Favourites and follows older than 13 months do not count, so that purging an old denial event (T5) cannot bring back what it excluded -> verify: red tests in test_consent_filter.py: a denied buyer has no row in either view although he has views, a favourite and a paid order; a buyer who denied and then agreed counts only later rows
3. featurestore/parity.py: views keyed by user_key are exempt from both refusals, `required_view_empty` and `dropped_more_than_N_percent`. item_popularity stays required and comes from the same export, so a broken export is still refused. Reason: with nobody consenting an empty user view is correct, and a wave of withdrawals must not refuse the run and keep the old keys online -> verify: test that a run where every user of the previous run has withdrawn is accepted and that online.reconcile deletes their keys; an empty item_popularity is still refused
4. Delete the old definitions and their SQL: als_interactions v1 and v2, rank_training v1, item_popularity v1, user_activity v2, user_preferences v1; regenerate features.lock with `python -m featurestore lock` -> verify: registry tests; one version per name except item_attributes
5. contexts/ai/recsys: config.py `_FIELDS` and the Settings defaults to als_interactions/v3, rank_training/v2, item_popularity/v2, user_activity/v3 and user_preferences/v2; two_tower/stage.py ITEM_VERSION 2, USER_VERSION 3, PREFERENCES_VERSION 2; ranker/contract.py FEATURE_VIEWS item_popularity 2; the version names in error messages (ranker/stage.py), .env.example, sample_data and docstrings; then the contract comment in contexts/ai/ai recommendation/contract/features.py -> verify: new test_config test that reads the registry and fails when a default path names a version that the registry does not hold or a per-user source without the consent rule; test_ranker_contract
6. infra/compose/services.yaml and infra/gitops/platform/recsys/cronjob.yaml: remove these path variables where they equal the code default -> verify: gitops manifest tests; grep for the old version paths outside history is empty
7. e2e: replace hard-coded versions in the drivers recsys, rgt, fir, rgd, mlr and fsd, recsys_job_flow.py, recsys_job_runner.py, rank_signal.py, unit/test_recsys_chain.py and the steps fsm, ofb, rgd and analytics_erasure with one constant module; make the scenarios that post tracking events send the agora_consent cookie with p=1 -> verify: featurestore and recsys feature groups
8. Delete recsys/ranker/cvr.py, tests/test_cvr_ranker.py, to_cvr_vector in ranker/features.py and the references in ranker/model.py, FEATURES.yaml and the comment in the ai service's ranking/linear.py; move the design notes out of `Known gaps` -> verify: recsys suite; grep cvr is empty

**Proof.** Red first: the two new consent tests on user_activity and user_preferences, the all-withdrawn run, and the default-path test. End to end in a feature env with the featurestore and recsys jobs: one buyer with p=0 and one with p=1 view and order the same listings and one review is hidden. After the export, materialize, dataset and recsys jobs with ENABLE_TWO_TOWER and ENABLE_GBDT on, the denied buyer is in no user view, dataset, Redis fs:user_* key or user cache; the model metadata names the new versions; and the hidden review is not in review_count.

**Depends on.** Track D merged; Coordinate with the money package for X-12 (order_facts)

**Touches.** contexts/ai/featurestore, contexts/ai/recsys, contexts/ai/ai (contract and ranking comments), infra/compose/services.yaml, infra/gitops/platform/recsys, e2e flows, steps and features, tools/devenv (recsys seed check)

**Risks.** X-12 changes how `orders` count cancelled and refunded lines, and it edits the same user_activity SQL: whoever lands second bumps to the next version. Consented traffic may be too small for the structural gate; the seed in agora_env already sends p=1. Old snapshots, old Redis keys and a promoted model that names item_popularity v1 stay on local volumes: recreate the features volume and run the chain once after the merge.

**Decisions**

- Re-pinning alone is not enough. als_interactions@v3 and rank_training@v2 fix ALS and GBDT, but two-tower also reads user_activity@v2 and user_preferences@v1, which have no consent filter, so both get new versions.
- Favourites, follows and orders are filtered too. Reason: the promise covers all data of that buyer used to personalise, not only tracking events.
- item_popularity and item_attributes stay unfiltered by consent. Reason: they are per-listing totals with no user key.
- Old versions are deleted, not kept. Reason: no production data, and a kept v1 is how this bug survived.
- cvr.py is deleted: no consumer exists.

## W1. Chat and gateway edge: room access, honest threads, bounded streams

Wave 1, size M, approved. Covers C-01, S-32, S-35, S-05, S-06, S-07.

**Goal.** Only the two participants of a thread can open its live room. Threads show the real product. Bad rich messages are refused. A stalled AI stream ends. The cockpit covers every RPC service the gateway forwards.

**Steps**

1. Change A (spec edge-stream-and-http-policy, code edge/gateway only, merges alone and first): give NewSSEHandler the chat client (call sites: server.go, realtime_test.go, sse_lifetime_test.go). For prefix chat, after resolve and the anonymous check, authorizeRoom makes ONE ChatService.GetThreadMessages call (thread_id = room id, page_size 1) through callRead with edge.outgoing(withPrincipal(r.Context(), p), r.Header), and discards the body. PermissionDenied and NotFound give the same 403 text; any other error gives 503. The call runs before watchStream and broker.Subscribe. Add the rule to the spec -> verify: realtime_test.go row 'authed chat' changes from 200 to 403 for a stranger; a participant gets 200 by header and by session cookie, and the fake sees that participant's id as principal; an unknown thread gets the same 403 body; chat down gives 503 and leaves no broker room
2. Prove that there is no call per event -> verify: a fake chat client counts 1 call after one open plus 100 RealtimeBroker.Broadcast calls; global, listing, user and ops rooms and an anonymous chat request make 0 calls
3. ChatForwarder.StreamChat (internal/edge/chat.go): use a cancellable upstream context and an idle timer that runs only while Recv waits, is stopped before stream.Send, and starts again for the next Recv. On expiry cancel the upstream and return deadline_exceeded. Use a 45 s constant with a constructor override for tests -> verify: a fake stream that sends one delta and stalls ends with deadline_exceeded and its upstream context is cancelled; a steady stream longer than the limit in total completes; a slow reader is not cut; expiry and revocation tests stay green
4. cockpitRoster (internal/edge/cockpit.go): add rows for promotion (Voucher, FlashSale, Subscription, Sponsored), analytics (AnalyticsQuery), referral (Referral, Sharing), verification, audit and eval (Labeling, EvalAdmin, Feedback), with names and ports from units.yaml. Add Session, AccountAdmin and Privacy to the identity row and Recommendation to the ai row -> verify: a new test walks the proto registry against the mux, as TestEveryServiceHandlerHasReadCap does, and fails for each served RPC service without a roster row; it is red first on all of the services named here
5. Change B (spec chat-service, code contexts/messaging/chat and apps/buyer): replace ListingOwner.OwnerOf with a method that returns seller id, title and first image key from the same GetListing response. GetOrCreateThread stores them and loses its title and image parameters; rpc/chat.go stops passing 'Sản phẩm' and an empty image. Update the stubs in app/run_test.go, chat/fake_test.go, rpc/fake_test.go and upstream/domain_test.go -> verify: rpc test with a fake listing expects the stored title and image key, and still one GetListing call
6. apps/buyer: src/lib/gateway/chat.ts maps listingImageUrl through getImageUrl; ChatView.tsx shows the thumbnail in the thread list and header, with today's fallback when empty; ChatView stops printing the raw payload under a listing card -> verify: Chat.test.tsx with and without image, and a card with a JSON payload shows no JSON
7. Service.SendRichMessage: accept only TEXT, LISTING_CARD and QUICK_REPLY; LISTING_CARD requires listing_id; a non-empty payload must be valid JSON of at most 4 KiB. Map the new errors to InvalidArgument in the rpc error table -> verify: table test (type 99, card without listing, bad JSON, 4097 bytes, valid card, plain text); a refusal saves no message and no outbox row; the existing round-trip test stays green unchanged
8. Quick replies: ListQuickReplies returns defaultQuickReplies for every seller; remove the repository method and add a migration that drops quick_replies. Keep the RPC, because the buyer chat uses it. Change the 'exactly its configured reply' scenario, the README table row and its known gap -> verify: migration up and down test, erasure tests and TestChatHandler_ListQuickReplies updated and green

**Proof.** Red: 'authed chat' for a stranger returns 200 today. End to end: with two buyers and one seller, the stranger gets 403 on /api/events/live?room=chat:<id>, the buyer and the seller get the connected event, and a new thread shows the real title and image in the buyer app.

**Depends on.** Track D merged

**Touches.** edge/gateway/internal/edge/{realtime,chat,cockpit,server}.go, contexts/messaging/chat/internal/{app,rpc,chat,store,upstream}, contexts/messaging/chat/README.md, apps/buyer/src/lib/gateway/chat.ts, apps/buyer/src/features/chat, openspec/specs/{edge-stream-and-http-policy,chat-service,ops-cockpit}, e2e/

**Risks.** Opening a chat room now depends on the chat service; it fails closed on purpose. The cockpit total throughput will rise, because it sums the roster rows and today leaves services out. Threads created earlier keep the old title; reset local data.

**Decisions**

- Check once at open, not per event: buyer_id and seller_id of a thread never change, and watchStream already ends a connection on token expiry or session revocation.
- Reuse GetThreadMessages with page_size 1, which already runs the participant check and does not mark anything read. A new GetThread RPC would add contract, forwarder and policy work for the same answer.
- No live push here. Broadcast still has no producer; S-08 stays parked. The owner named the authorization bug, so the endpoint stays.
- The listing title and image are a snapshot taken when the thread is created, as the existing columns intend. Titles are at most 200 characters, so they fit the 255 column.
- The idle limit is a constant, not a setting. The chat path in the ai unit waits 8 s by default for a first token, so 45 s leaves room for fallback models.

## W2. Seller app: Vietnam time in marketing forms, correct plan message, KYC reason

Wave 1, size S, approved. Covers C-04, X-43, P2-TL-KYCREASON.

**Goal.** A seller in any browser time zone creates vouchers and flash sales at the Vietnam time typed, sees that time back, is told which plan is really active, and gets a clear text for a wrong document type.

**Steps**

1. Add parseVnDateTimeLocal(raw): Date | null and toVnDateTimeLocal(at): string to packages/web/contract/src/date-time.ts. Parse accepts only YYYY-MM-DDTHH:mm and appends :00+07:00; the formatter returns an empty string for an invalid instant, as the admin one does. Re-export both from the seller src/domain/dateTime.ts -> verify: unit test under TZ=UTC, America/Los_Angeles and Asia/Ho_Chi_Minh; parse of 2026-11-01T08:00 is 01:00Z; toVnDateTimeLocal(parse(x)) equals x, including 00:30 and 23:30
2. Use the parser in both validate() and submit() of ShopVoucherForm.tsx and FlashSaleForm.tsx (features/seller/marketing) in place of new Date(f.start) and new Date(f.end); label the fields 'Bắt đầu (giờ Việt Nam)' and 'Kết thúc (giờ Việt Nam)' -> verify: both form tests run with a non-Vietnam TZ and assert the exact instants passed to createShopVoucherAction and createCampaignAction; an empty or malformed value still shows the field error
3. Show existing values with the hour: VoucherTab.tsx and FlashSaleTab.tsx use formatDateTime instead of formatDate for startsAt and endsAt -> verify: tab tests expect 08:00 Vietnam time for 01:00Z under TZ=America/Los_Angeles
4. Replace the three admin parsers (parseLocalDateTime in campaignForm.ts, parseVnDateTime in voucherForm.ts, parseUntil in userActions.ts) and the admin toVnDateTimeLocal with the shared pair -> verify: existing admin tests stay green; grep finds '+07:00' parsing in one source file
5. Plan message: add planId to ViewSubscription and mapSubscription in promotion-subscription.ts; subscribe() and subscribeAction return the activated plan id, tier text and period end; plans/page.tsx passes currentPlanId to SubscribeButton -> verify: gateway and actions tests cover the returned data
6. SubscribeButton text: activated id equals the requested id -> 'Đã đăng ký gói <tên>'; direction is downgrade and the activated id is still the current plan -> 'Sẽ chuyển sang gói đã chọn từ <ngày>'; any other id -> a warning that names the plan that was activated -> verify: four tests, including an upgrade that returns the current plan, which must warn; the mismatch test is red today
7. Add document_type_invalid to REASON_TEXTS in domain/verificationStatus.ts; suspected_fraud and other keep the generic text -> verify: verificationStatus.test.ts covers all three

**Proof.** Red: with TZ=America/Los_Angeles the form sends an instant that is not 08:00 in UTC+7. End to end: Playwright with timezoneId America/Los_Angeles creates a shop voucher from the seller app; the row shows the typed time and ListMyShopVouchers returns the UTC+7 instant.

**Depends on.** Track D merged

**Touches.** packages/web/contract/src/date-time.ts, apps/seller/src/{domain,features/seller}, apps/seller/src/lib/gateway/promotion-subscription.ts, apps/seller/src/app/seller/plans/page.tsx, apps/admin/src/{domain,features}, openspec/specs/{seller-marketing-hub,seller-plan-ui,seller-kyc-ui,frontend-local-time}, e2e/

**Risks.** The dateTimeUsage tests forbid ad hoc date code in the apps, so the helpers must live in the shared module. The seller-plan-ui spec fixes the toast 'Đã đăng ký gói', so its scenario and e2e text change too.

**Decisions**

- Both seller forms only create, so no stored value is loaded into a field today. The formatting gap is in the lists, which show the correct Vietnam day without the hour. toVnDateTimeLocal is shared because admin edit forms already need it and a later seller edit form must be its exact inverse.
- Compare plan ids, not only tiers as the report suggested. The backend keeps the current tier on a normal downgrade, so a plain tier comparison would flag every downgrade. The real mismatch comes from resumePaid, which completes an earlier paid attempt.
- suspected_fraud is not disclosed to the seller. No shared KYC label package.

## W3. Notifications: mark as read, remove the digest option

Wave 1, 5, size S, approved. Covers C-13, S-39.

**Goal.** Unread notifications can be cleared one by one or all at once, and the form no longer offers a digest that is never sent.

**Corrections**

- Split into two PRs in different waves: change A in wave 1, change B in wave 5. The buf.yaml entry of change B is replaced by M7.

**Steps**

1. Change A (buyer app only, merges alone and first): add markNotificationRead(id) and markAllNotificationsRead() to apps/buyer/src/lib/gateway/notification.ts, both over NotificationService.MarkAsRead (an empty id marks all rows of the caller), and two server actions that revalidate /notifications. The single action refuses an empty id -> verify: actions.test.ts; the empty-id case makes 0 gateway calls
2. Extract the row link of NotificationsView.tsx into a small client leaf. A plain click on an unread row awaits the action, ignores its failure and then navigates; a modified click keeps browser behaviour and still fires the action; a row without a link only marks as read; a read row makes no call -> verify: component tests for unread, read, failure, no link and seller-app link
3. Add 'Đánh dấu tất cả đã đọc', shown when the totalUnread that ListNotifications already returns is above 0, with pending state and an error toast. The page drops this number today, so pass it through -> verify: page.test.tsx replaces 'renders no mark-all-read control' and covers unread rows that lie outside the 100-row window
4. Correct the ui-account requirement and scenario that say there is no backend, and the code comment that says there is no RPC -> verify: openspec validate --strict and features-check
5. Change B (digest removal): remove DigestFrequency and NotificationPrefs.digest_freq in contracts (reserve number 2 and the name), the digest code and ListUsersByDigestFreq in contexts/messaging/notification, the digest_freq column and its index by a new migration, and the select in NotificationPrefsForm.tsx with its action parameter -> verify: grep for digest_freq and DigestFreq is empty outside history and migrations; prefs store tests and the web and Go builds pass
6. The local proto job runs buf breaking and has no exception path. In the same commit add a breaking.ignore_only entry in buf.yaml for this one file and only the rules it trips (field and enum deletion); delete the entry once the change is on main -> verify: the proto job is green, and a scratch deletion in another proto file still fails it
7. Update the default-preferences requirement and scenarios in notification-service-runtime and the service README -> verify: spec lint and docs-sync

**Proof.** Red: a test that clicks an unread row and expects one MarkAsRead call. End to end: a buyer with two unread notifications opens one, returns and sees one unread; 'mark all' leaves zero, and GetUnreadCount returns 0 while another user's count does not change.

**Depends on.** Track D merged

**Touches.** apps/buyer/src/features/notification, apps/buyer/src/lib/gateway/notification.ts, apps/buyer/src/app/(shop)/notifications/page.tsx, contracts/platform/notification/v1/notification.proto, contracts/buf.yaml, contexts/messaging/notification/internal/{prefs,store,rpc}, openspec/specs/{ui-account,notification-service-runtime}, e2e/

**Risks.** buf uses the FILE rule set, which rejects a deleted field even when it is reserved. The exception must stay limited to one file. Rebuild notification, gateway and buyer together for change B.

**Decisions**

- Mark-all is included. The report says a bulk RPC does not exist, but MarkAsRead with an empty id already marks all, with a passing spec scenario.
- The digest is removed, not built: there is only an in-app inbox.
- No header bell or live counter; nobody asked for one.

## W8. Web configuration, small duplicates and test evidence

Wave 1, 7, size M, default. Covers P2-AN-BUG11, S-20, S-25, S-27, S-28, S-29, X-31, X-38, X-45, P1-08, P2-DAI-VARIANT.

**Goal.** Each web setting has one documented way to be set, dead settings and copies are gone, and a failed e2e step leaves a screenshot.

**Corrections**

- Remove the last step (six entries of apps/buyer/FEATURES.yaml and the README count); D4 owns it. Take the screenshot step out as a small separate PR in wave 1, or drop it if track D took it. Depends on W6, M7 and T3 for gaps.md, web/template and compose.

**Steps**

1. First, because it helps every later run: in e2e/tests/conftest.py, pytest_bdd_step_error gets the world with request.getfixturevalue('world') and logs a failure to save instead of hiding it -> verify: a deliberately failing step in a scratch scenario leaves a PNG; when the save fails there is a log line and the original step error is still the one reported
2. decodePrincipal: payloadOf in packages/web/session/src/token.ts decodes the bytes with TextDecoder before JSON.parse -> verify: a token with the name 'Nguyễn Văn Ánh' round-trips; malformed tokens still return null
3. Remove serviceName and OTEL_SERVICE_NAME from packages/web/gateway-server/src/config.ts, the web app READMEs and ADR FE-0006; leave the gateway's own OTEL_SERVICE_NAME -> verify: grep finds no reader in the web code; web type check and tests pass
4. Fix the two public URLs that are baked at build but passed only at runtime: give NEXT_PUBLIC_SITE_URL (buyer) and NEXT_PUBLIC_BUYER_APP_URL (seller) as build args in infra/compose/services.yaml and delete the web runtime entries that have no effect. Keep each app's own hand-off origin (NEXT_PUBLIC_BUYER_APP_URL in the buyer app, NEXT_PUBLIC_SELLER_APP_URL in the seller app) at runtime, and do not add an ARG for it. State in each README which keys are build time and which are runtime -> verify: build with a non-default URL; the canonical link and the seller's buyer link show it; the hand-off e2e passes in a feature environment on shifted ports
5. Prepare the lines for the .env.example files, including a new one for admin and the removal of OTEL_SERVICE_NAME and FLAG_ENTITY_SALT, and hand them to the owner, because a hook blocks agents on these files -> verify: a test compares the ARG names in each Dockerfile with the README table
6. Terms version: onboardingTerms.ts holds a plain constant, because its environment key is set nowhere. A test compares it with the first entry of SELLER_TERMS_VERSIONS in compose and in the GitOps identity file, and with the front matter of dieu-khoan-nguoi-ban.md; set that page to 2026-11-02 -> verify: red today on the legal page, then green
7. Delete apps/buyer/src/app/api/listings; /api/suggest logs the error without the query and returns 502 -> verify: route test; the SearchBar test still shows no suggestions on 502
8. Share identical files in packages/web: useRouteRetry.ts (three apps), the admin and seller LinkButton.tsx, globals.css of buyer and seller, and an image URL function that takes its base as an argument. Leave a file in place if the boundaries check forbids the move -> verify: package boundaries check, app tests, visual check of one page per app
9. Template: pass the image URL function to mapListing in packages/web/template, show the image and remove row G1 from gaps.md and gaps.test.mjs in one commit -> verify: template and gaps tests
10. Delete getVariant, its export, its test and its requirement in buyer-ai-surfaces-ui, with ExperimentExposure and FLAG_ENTITY_SALT, which have no other user -> verify: grep and features-check; the home-feed-ranker flag in the ai unit and the experiment_exposure event in gateway and analytics are untouched
11. Settle the six planned entries of apps/buyer/FEATURES.yaml: orders.detail-anatomy, account.referral, account.following-tabs, account.favorites-url-state, listing.pdp-anatomy, listing.pdp-ai-recs-hidden. Mark each unit-verified with the test name; add one scenario only where no test covers the behaviour. Drop the counts from the README -> verify: features --strict shows no planned entry for these ids

**Proof.** Red: the UTF-8 token test, the terms version test and the screenshot test. End to end: build the apps with custom URLs, run one smoke scenario per app, and check one forced failure for its screenshot.

**Depends on.** Track D merged

**Touches.** e2e/tests/conftest.py, packages/web/{session,gateway-server,ui,contract,template,scripts}, apps/{buyer,seller,admin}, infra/compose/services.yaml, docs/frontend/gaps.md, docs/adr, openspec/specs/{buyer-ai-surfaces-ui,frontend-legal-pages}

**Risks.** This package is a set of small independent commits; split the PR if review gets slow. W6 also edits gaps.md and gaps.test.mjs, on other rows, so the second to merge rebases. Track D already merged a compose cleanup on its branch: read the new compose file first and skip entries that are gone.

**Decisions**

- S-25 and X-38 are closed by deletion. Nothing in the web code reads serviceName, so no trace carries the wrong name; it is a dead setting.
- The hand-off origins stay at runtime. The feature environment tool sets them per port at runtime, and an empty build arg would bake an empty value and send every environment back to localhost:3000 or 3001.
- The screenshot fix is three lines. An autouse fixture already creates the world for every scenario, so the hook starts no new browser. The Track D session may take it before its full e2e run; if so, drop it here.
- OrderStatusBadge.tsx stays per app: it needs both the contract and the ui package, and ui does not depend on contract. LoginForm, dispute actions and the buyer LinkButton stay per app, because they differ.
- The shared image URL function takes the base as an argument, so the shared package reads no environment.

## D3. Spec proofs and purposes checked by one script

Wave 2, size L, approved. Covers P2-SPEC-PURPOSE, X-07, X-08, X-49.

**Goal.** Every name and file on a VERIFIED BY line in openspec/specs exists at the place given, every main spec has a real Purpose, and the local gate fails when either breaks.

**Corrections**

- Start only after the wave 1 changes are archived. While it runs, no other package edits openspec/specs directly; wave 2 changes are archived after D3 merges. The gate message must say that a renamed or deleted test needs its proof line changed in the same PR.

**Steps**

1. Confirm that Track D merged branch td/specfix (commits 4d9f6412a and e2ed26d3b). It repairs the 25 eval proofs and rewrites the renamed tests and package paths in 53 specs. If it was not merged, merge it first and do not redo it -> verify: `grep -rnE 'internal/(service|handler|repository|bootstrap)' openspec/specs` gives about 12 lines instead of 512; six of them are rules that forbid the old layout
2. Take over the checker of that lane (~/.cache/agora-env/track-d/scratch/proofs/check_proofs.py) as tools/asdlc/spec_proofs.py. Read unit names and paths from units.yaml instead of its directory guesses. Check only, no write mode -> verify: unit tests on small fixtures: a renamed Go test, a moved package, a deleted scenario, an it.each title, a line with no name
3. Repair the rest by hand, spec by spec: 113 stale lines in 37 specs at the last run of the lane (109 missing names, 7 missing files), led by flash-sale-admin 14, audit-log-query 9, audit-viewer-ui 8. In 11 scenarios another proof is still named: drop the dead name. In 102 no proof is left, mostly because the slim e2e suite removed the scenario: take the test from the FEATURES.yaml entry, after reading the test body -> verify: `spec_proofs.py` reports 0 stale lines
4. Where no test proves a scenario, write the smallest unit test, or remove the scenario through an OpenSpec delta if the behaviour is gone. A new test for existing behaviour is green at the base, so its commit needs a `Red-First-Exempt` trailer -> verify: each new test goes red when the behaviour is broken by hand; the tdd job reports EXEMPT
5. Replace `team-listing` with `listing` in flash-sale-admin (lines 131 and 175) -> verify: grep team-listing in openspec/specs is empty
6. Write the Purpose of each spec that still has the placeholder (83 or 84, depending on the last archive), one sentence from its requirements -> verify: `grep -rl 'TBD - created by archiving' openspec/specs` is empty
7. Gate: call spec_proofs.py, which also fails on a placeholder Purpose, from job_repo of tools/asdlc/ci_local.sh, and add it to the job table in docs/asdlc/ci.md. Its error text says how to fix each kind -> verify: renaming one Go test in a scratch copy turns the repo job red

**Proof.** Red: the script exits 1 on the tree before the repair. Green: it exits 0 after it, `openspec validate --specs --strict` passes, and the repo job fails on a deliberately renamed test and on a placeholder Purpose.

**Depends on.** Track D merged, including td/specfix

**Touches.** tools/asdlc/spec_proofs.py, tools/asdlc/tests/test_spec_proofs.py, tools/asdlc/ci_local.sh, openspec/specs/**, docs/asdlc/ci.md, a few unit tests in the units of the 37 specs

**Risks.** The parser reads free text, so false positives are possible; fix the parser and add no ignore list. A hand repair can hide a scenario that nothing tests, so the reviewer reads the test body, not its title. The diff is large: run it early, before the other clusters change openspec/specs.

**Decisions**

- Main specs are edited directly for proof lines, purposes and unit names, with no delta, as Track D does. A removed or changed scenario does need a delta
- No automatic rewrite mode: Track D already did the mechanical part, and what is left needs a reader
- The archive skill is not edited: the openspec tool generates it and would overwrite the text. The gate message carries the instruction
- Archived deltas are not touched
- Two commits, purposes and proofs, so that review effort goes to the second

## M2. A ban cancels and refunds the seller's unshipped orders

Wave 2, size M, approved. Covers P1-05, X-47.

**Goal.** When a seller is BANNED, every unshipped order is cancelled by the system and paid ones are refunded once. SUSPENDED and RESTRICTED change nothing.

**Corrections**

- State in the proposal that unpaid online and cash-on-delivery orders of a banned seller are cancelled too, without a refund. The owner decided this on 2026-12-23 (plan.md section 2).

**Steps**

1. OpenSpec change banned-seller-orders: new requirement in order-lifecycle-guards, deltas on order-advertised-price (scenario 'Cancel calls release for every item'), order-user-erasure, notification-order-work and ui-orders -> verify: validate --strict
2. contracts: CancelReason CANCEL_REASON_SELLER_UNAVAILABLE = 8, system only. Update the pinned enum list and comment checks in lifecycle_compat_test.go. Reject it from buyers in OrderHandler.CancelOrder beside the two reserved reasons (snapshot team-order/internal/rpc/order.go:246) -> verify: contract test, rpc test gives PERMISSION_DENIED
3. X-47a: add flash_release_owed to the claimed store.Order (it is not in orderColumns today) and call releaseOrderFlashHolds only when it is true -> verify: red test, a cancel of an order placed without a flash hold makes 0 promotion calls; an order whose flash_held is NULL still releases
4. X-47b: settleStalePendingSagas remembers the first promotion-down error (isPromotionDown) and makes no more voucher or flash release calls in that tick, but still releases stock and settles sagas without promotion holds. releaseRecordedHolds and releaseRecordedFlashHolds must return the error, not only a bool -> verify: red test, 100 stale sagas with promotion down make 1 failed promotion call, and a stock-only saga is still settled
5. Migration: seller_enforcement(seller_id PK, banned BOOLEAN, changed_at TIMESTAMPTZ) -> verify: migration test
6. The identity.events handler (snapshot team-order/internal/events/user_erasure.go) also handles UserStatusChanged. Upsert banned = (status == BANNED) only WHERE the stored changed_at is older. It only stores state and cancels nothing. Missing user_id, missing changed_at or an unknown status is a permanent error -> verify: tests for redelivery, an older event after a newer one, bad events go to the DLQ, SUSPENDED, RESTRICTED and ACTIVE store false
7. Add ActorEnforcement with Pending -> Cancelled and Paid -> Cancelled. Do NOT add Paid -> Cancelled to ActorSystem: systemCancelFrom is derived from it, and payment expiry could then cancel paid orders. CancelOrderWithReason picks the from-set by reason -> verify: transition table test, and a test that PAYMENT_EXPIRED still loses against a Paid order
8. ListCancellableOfBannedSellers (join seller_enforcement, status IN (1,2), oldest first, limit 100) and OrderService.CancelBannedSellerOrders, the last pass of SweepLifecycle, using the same claim as every cancel. This pass does not release flash holds inline: the claim already marks flash_release_owed and SweepOwedFlashReleases does the work, so 100 orders cannot each wait 30 seconds for promotion. Stop the pass when ctx ends -> verify: Postgres test, 150 orders need two ticks, a second replica cancels none twice, each order has exactly one OrderCancelled row, and a flash order gets its hold released by the owed sweep
9. FindReminderDue (the payment reminder) skips sellers with banned = true, so a buyer is not asked to pay an order that is about to be cancelled -> verify: store test
10. Race tests on Postgres: ship against ban-cancel, and PaymentSettled against ban-cancel, 50 runs each -> verify: one winner per run; a shipped order has no OrderCancelled row, a cancelled order has no shipment row
11. No payment code: previous_status PAID already goes to RefundCancelledOrder (key cancel:<order_id>). PENDING goes to VoidCancelledOrder, which falls back to that same refund when the payment settled meanwhile -> verify: settlement tests with the new reason code: refund once on redelivery, and a payment settled just before a Pending cancel is refunded with no seller credit
12. Notification: OrderCancelled with SELLER_UNAVAILABLE tells the buyer (today only PAYMENT_EXPIRED does); mention the refund only when previous_status is PAID. Neutral text that does not say the seller is banned. The buyer order detail shows the same neutral reason beside the PAYMENT_EXPIRED one (snapshot team-frontend/src/features/order/domain/orderDetail.ts:81) -> verify: order_test cases and vitest
13. EraseUser also deletes the seller_enforcement row. The apps/admin ban form (UsersView) warns that unshipped orders will be cancelled and refunded and that lifting the ban does not restore them -> verify: store test and vitest
14. docs/architecture CONTEXT_MAP: UserStatusChanged is consumed by listing and order -> verify: repo-doctor clean

**Proof.** Red first: a Paid order of a seller with a BANNED event stays Paid after SweepLifecycle. End to end: a checkout with shops A and B is paid, another order of A is already shipped, and an admin bans A. A's unshipped order becomes CANCELLED and its payment REFUNDED once, B's order stays PAID, A's shipped order stays SHIPPED, stock returns and the buyer gets one notification. The same run with SUSPENDED changes nothing. Lift the ban: a new order of A is not cancelled.

**Depends on.** Track D merged; M1 (merge order only: both edit SweepLifecycle and the order enums)

**Touches.** contracts/platform/order/v1/order.proto and its descriptor tests, contexts/ordering/order/internal/{order,store,rpc,events,app}, contexts/messaging/notification/internal/events/order.go, contexts/payment/payment/internal/settlement (tests only), apps/admin/src/features/admin, apps/buyer/src/features/order, docs/architecture/CONTEXT_MAP.md, e2e/, openspec/

**Risks.** A ban by mistake is not reversible for orders already cancelled. A paid order's voucher stays used, as with every cancel of a paid order today. If the listing service is down, each cancel waits up to 2 seconds for its stock release, so a full batch can delay the next tick by some minutes; nothing is lost, because the reservation sweep retries. Refunds of money already paid out make the banned seller's wallet negative and the platform carries that loss.

**Decisions**

- Stored state plus a sweep, not a one-time loop in the consumer. It covers a crash in the middle, an order placed before the listings are hidden, and an order paid after the ban.
- Ship against ban: both are compare-and-set updates on the same order row. If the shipment wins, the order continues; if the cancel wins, ShipOrder gets a status conflict. No extra lock.
- Pending orders, online and COD, are cancelled too: a banned seller cannot log in or refresh a session, so nobody can ship them, and an unpaid one could otherwise still be paid.
- An order ships as a whole and each shop in a checkout has its own order and payment, so 'partly shipped' only means that some sibling orders are shipped. Only the banned shop's unshipped orders are touched. The shared platform voucher hold is released only when every sibling is cancelled unpaid (existing rule), and the platform's voucher share is clawed back per refund.
- Lifting the ban stops further cancels; cancelled orders stay cancelled. A cancel already listed at that moment may finish.
- Shipped orders keep their normal path: auto-complete, auto-approved return, then the M1 refund. None of these needs the banned seller.
- A refund after a payout can make the wallet negative; the buyer is refunded anyway.
- The existing identity consumer group is reused; no new group or DLQ.

## M3. Admin payout queue, with one payout path for sellers

Wave 2, size L, approved. Covers P2-AN-PAYOUT, S-49, P1-12.

**Goal.** An admin can see pending payouts and complete or reject them, with audit. Every payout a seller requests in the product appears in that queue.

**Corrections**

- Name the buf.yaml entry exactly: ignore_only for payment.proto with the RPC and message deletion rules, only in this PR. Keep the scenario names in payout_kyc_gate.feature stable where possible, because D4 cites one.

**Steps**

1. OpenSpec change admin-payout-queue: deltas on seller-payout-holdback (remove 'The RPC SHALL NOT be routed at the gateway' and the requirement 'A wallet payout request is idempotent on its key'), payout-kyc-gate, payment-access-control, trust-legal-contract, audit-query-contract, edge-route-policy and ui-seller -> verify: validate --strict
2. Fix the gap first: the seller screen calls RequestWalletPayout, which writes only a PENDING wallet_ledger row and no payout_requests row (snapshot team-payment/internal/payment/wallet_ledger.go:92-117), so ResolvePayout can never find it. The PayoutButton modal gains bank, account number and account name, and its action calls RequestPayout. One key per submission; while an attempt has no answer the fields are locked, because a replay returns the first payout with its first bank details -> verify: vitest, and an rpc test that the payout is in payout_requests with its ledger_entry_id
3. Delete RequestWalletPayout: RPC, messages, handler, RequestWalletPayoutOnce, gateway forwarder, apps/seller gateway client, and e2e callers (plp_support.py, pear_authz_payout_steps.py, payout_kyc_gate.feature, seller_wallet_access.feature). Update the tests that pin it: trust_legal_compat_test.go, monetization_compat_test.go, team-payment/readme_test.go:171, FEATURES.yaml. Keep AppendDebitOnce, which ChargeSellerFee uses -> verify: zero-hit grep, contract and payment suites green
4. contracts: ListPayouts(status, page) for admins returning rows {payout, seller_balance, can_complete}; add resolution_reason and resolved_at to PayoutRequest -> verify: contract test
5. payment: store ListPayoutsByStatus, oldest first with stable paging; the balance and can_complete of the listed sellers come from one query per page, not one per row. The handler requires scope admin. The full account number is returned only for PENDING rows; other rows are masked by the server -> verify: store paging test; rpc tests for seller, anonymous and admin, and for the mask
6. ResolvePayoutTx: under the seller lock, refuse COMPLETED with FAILED_PRECONDITION reason SELLER_BALANCE_SHORT when the ledger balance minus the money still on hold is below 0. This is the same rule as at request time (computeWithdrawal and loadHeldCredits, so pass Holdback in). REJECTED stays allowed and returns the held amount through the existing payout-reject:<id> entry. A repeat of the same outcome stays a no-op and is checked before this rule -> verify: red Postgres tests. (1) credit 100, payout 100, refund 100: COMPLETED refused, REJECTED brings the balance to 0. (2) the same plus a new sale of 200 still on hold: COMPLETED still refused. (3) two payouts of 50, refund 50: rejecting one makes the other completable
7. ResolvePayout refuses REJECTED without a reason (INVALID_ARGUMENT), because the seller reads it -> verify: rpc test
8. gateway: forward ListPayouts with callRead and ResolvePayout with callWrite, and add both to adminProcedures (snapshot team-gateway/internal/edge/policy.go) -> verify: pinned policy test, seller 403, anonymous 401, ResolvePayout is not retried
9. apps/admin /admin/payouts: nav item, status filter, table (seller, amount, bank, masked account number, date, seller balance), confirm dialog with the full account number, reject requires a reason, complete is disabled with an explanation when can_complete is false. A conflict reloads the row with 'đã được xử lý' -> verify: vitest for list, complete, reject, conflict and audit-unavailable errors
10. apps/seller wallet: show payout history from ListPayoutHistory with status and reject reason -> verify: vitest
11. Audit: add payment.resolve_payout to the catalogue comment in audit.proto, whose count goes from 27 to 28 -> verify: contract comment test, and the event is visible in the admin audit page in the e2e run
12. READMEs of payment and gateway: remove the known gap 'Nothing resolves a payout on its own' -> verify: docs-sync

**Proof.** Red first: a payout requested through the seller screen's action is missing from payout_requests. End to end: a verified seller requests two payouts in the UI, and an admin completes one and rejects the other. The ledger shows one COMPLETED debit, and one REJECTED debit with one positive reversal; the balance equals the start minus the completed amount. pending_payouts is 0 and the audit log has two payment.resolve_payout events. A second click changes nothing.

**Depends on.** Track D merged

**Touches.** contracts/platform/{payment,audit,identity}/v1 (payment.proto, audit.proto, descriptor tests), contexts/payment/payment/internal/{payment,store,rpc}, edge/gateway/internal/edge/{payment.go,policy.go}, apps/admin/src/{app/admin/payouts,features/admin,lib/gateway}, apps/seller/src/{app/seller/wallet,features/seller,lib/gateway}, e2e/, openspec/

**Risks.** Removing an RPC is a breaking contract change, so the buf breaking check needs a recorded exception; acceptable because nothing is in production. PENDING wallet payouts already in a local database stay unresolved; reset the database. Bank details reach the admin browser: never log them and keep them out of URLs and audit metadata. An admin who is also a seller can resolve their own payout; it is audited, but there is no four-eyes rule.

**Decisions**

- One payout path instead of a queue that also reads bare ledger rows: without bank details an admin cannot pay anyone, and pending_payouts counts only payout_requests.
- The amount is already debited when requested, so approval moves no balance and rejection returns it. The queue never calculates money; the server says whether a payout can be completed.
- A payout is not completed when refunds after the request have already used that money. Rejecting lets the returned amount cover the debt.
- The rule subtracts money still on hold; otherwise one new sale would hide the debt, and that sale can still be refunded.
- A ban does not reject payouts automatically; the admin decides, seeing the balance.
- Audit is written before the change and a failure blocks it (existing auditx gate). A refused resolve therefore also leaves an audit entry, as admin refunds do today.
- P1-12: payout resolution is already audited; only the catalogue comment is wrong. The two team-ai tag routes are internal: the gateway does not route them and only tests call them, so auditing them is not built. Seller refunds and payout requests are recorded in the ledger.
- No automatic mock provider: the owner chose the admin screen.

## T5. Analytics privacy: retention, erasure in the relay, bad records, consent parser, one warehouse

Wave 2, size M, approved. Covers P1-22, P2-AF-RETENTION, C-07, S-03, P1-23, P1-24, P1-21, S-02.

**Goal.** Tracking data really ends after 13 months, an erased user cannot come back into the GA4 relay through a late event, and undecodable records are kept for inspection instead of being lost.

**Corrections**

- 2026-12-24: fix/leftovers-all makes the analytics engagement consumer skip event types it has no fact for. Reread it before step work.
- Must be fully merged before M5 starts. Merge change A, then change B. Read the consume package as track D leaves it before exporting the dead-letter helper, because a track D follow-up edits the same SDK package.

**Steps**

1. Change A `analytics-retention-and-dlq`: deltas for tracking, tracking-consent, analytics-service-runtime (the text that skips and logs an undecodable record without dead-lettering its batch), ga4-export-import and ga4-purchase-relay -> verify: validate --strict
2. contexts/analytics/analytics/internal/warehouse/duckdb: Writer.PurgeTracking(ctx, before) deletes tracking_events by occurred_at and ga4_sessions by session start; config TRACKING_RETENTION_MONTHS default 13, must be above 0; one daily lifecycle.Every with RunAtStart in RunConsumer. The Parquet export rewrites whole tables, so it follows -> verify: red test: a row 13 months and 1 day old disappears from the table and from the next export; a row of 12 months stays; order_facts and engagement_facts are untouched
3. internal/ga4relay: table ga4_relay_erased(user_hmac PK, erased_at) in the relay database, keyed with ERASURE_TOMBSTONE_SECRET; EraseUser inserts the tombstone and deletes the mapping in one transaction; Put checks the tombstone in the same statement or transaction as the write, because tracking and erasure run in different consumers. Make sure the relay process loads the secret and that its cluster manifest supplies it -> verify: red test: erase, then handle a late consented tracking event, then Get finds nothing; the same with Put and EraseUser running at once
4. internal/events/handlers.go NewBatchHandler and NewListingHandler: publish each undecodable record to the configured DLQ topic through RedactingDLQ (the listing consumer uses the plain producer today) with the SDK dead-letter headers, then write the good ones. The SDK helper deadLetter is private, so export it from packages/go/pkg/consume. A failed publish returns a transient error so the batch is retried. An unknown but valid envelope is still skipped. Count decode failures once, after the batch succeeds -> verify: tests: one bad record among 100 gives 99 rows and one DLQ record; a DLQ error commits nothing and gives no duplicate rows after the retry; no raw key in the headers or logs
5. packages/web/analytics/src/consent.ts parseConsent: a repeated key or a part without `=` returns denied(), as edge/gateway consent_cookie.go does -> verify: one shared table of cookie strings used by the vitest and the Go test
6. apps/buyer AnalyticsProvider.tsx: on withdrawal push {event: 'ga4_identity', user_id: null} when an id was pushed before -> verify: vitest red then green
7. README: state the accepted lag (the relay reacts to the next denied event, DLQ copies live 7 days) and correct the wrong DLQ bullet -> verify: docs tests in internal/docs
8. Change B `remove-bigquery-warehouse`: delete internal/warehouse/bigquery, config.DriverBigQuery, WAREHOUSE_DRIVER and the *duckdb.Writer type checks in app/consumer.go, with the variable in both cluster manifests, the two e2e recsys drivers and the specs that name it. Keep internal/ga4import/bigquery.go and its project setting, which is a data source -> verify: analytics suite; grep WAREHOUSE_DRIVER is empty outside history; the server still answers queries

**Proof.** Red first: the purge, relay tombstone and bad-record tests above. End to end: post consented events, insert one row dated 14 months back, restart analytics and run an export: the old row is in neither DuckDB nor Parquet and the reports still answer. Produce one corrupt record on analytics.events and one on listing.events and find each on its DLQ topic while later records are stored.

**Depends on.** Track D merged

**Touches.** contexts/analytics/analytics, packages/web/analytics, packages/go/pkg/consume (export the DLQ record helper), apps/buyer, edge/gateway (consent test only), infra/compose/services.yaml, infra/gitops/platform (analytics), e2e

**Risks.** DuckDB has one writer, so the purge must run in the consumer process, not in a separate job. A warehouse error after the DLQ publish repeats the DLQ record on retry; that is harmless. RedactingDLQ returns an envelope it cannot decode unchanged, so a corrupt record may hold personal data for the topic's 7 days; that is one row in the DPO list. Changes A and B both touch app/consumer.go, so merge A first.

**Decisions**

- 13 months, by occurred_at, with one setting. Reason: the owner accepted the number on 2026-10-11 and the DPO may change it later.
- order_facts is not purged. Reason: it is business data with its own basis (ADR-0013), and the money cluster changes it.
- The remaining relay lag is accepted (option a). Clearing user_id on withdrawal is done now.
- The BigQuery warehouse driver is removed. Reason: it has no query path and nothing is deployed; the GA4 import source stays.

## T7. AI traces: real latency and cost, one central mask, honest latency spec

Wave 2, size M, approved. Covers P2-EVAL-D5, S-65, X-21, X-11, P2-ML-LEFT.

**Goal.** The A/B dashboard shows real numbers or no data, no trace leaves the AI service unmasked, and the specs stop promising a latency nobody measures.

**Steps**

1. OpenSpec change `ai-trace-numbers-and-mask`: deltas for llm-inference-resilience (reverses `traces are not redacted by team-ai`), eval-snapshot, eval-dashboards, and recommendations (requirement `Recommend stays within the latency budget`) -> verify: validate --strict
2. contexts/ai/ai shopping.py: measure answer() with time.perf_counter from entry to the reply, excluding the deferred guard; carry usage_metadata of the model result in AssistantReply, also when the reply falls back after a model answer, and add up regenerate calls. _export_trace writes latency_ms as a whole number, and token_cost rounded to 6 decimals only when the provider reported usage and the two new optional price settings (input and output, per million tokens) are set -> verify: unit test with a fake model that reports usage; the mock backend writes latency and no cost
3. contexts/ai/eval internal/langfuse/client.go asFloat: also accept a numeric string, because export_trace sends every metadata value as a string through json.dumps; refuse NaN and Inf -> verify: red test that feeds the exact metadata produced by the Python test (one shared JSON fixture) and gets non-nil LatencyMS and TokenCost
4. contexts/ai/eval: internal/analytics/analytics.go upsertDaily turns missing values into 0 with COALESCE, and eval_ab_daily declares both columns NOT NULL DEFAULT 0. Make p95_latency_ms and token_cost nullable in a new migration, drop both COALESCE calls, and let the ab-arms panel show `no data` -> verify: red PG test: an arm whose traces have no cost has NULL, not 0, in eval_dash.ab_arm_metrics
5. _build_langfuse_client passes mask=, a function that walks strings in input, output and metadata with RedactionPolicy.redact_text. It leaves a string that is only a number or only a UUID or hex id as it is, because the phone pattern matches a decimal such as 0.123456789 and eval joins on request_id. It must not use redact_mapping, whose key rule contains `token` and would replace token_cost. Delete RedactionPolicy.from_trace_content and the notes about LLM_TRACE_CONTENT -> verify: tests: a phone number and an email in a callback trace are masked; token_cost, latency_ms, request_id, arm and prices survive; a mask error drops the content instead of sending it raw
6. application.py shutdown: flush the trackers through LangfuseLLMTracker.flush() instead of the global get_client(), after the deferred exports have finished -> verify: test that a buffered trace and a deferred export are flushed at shutdown
7. contexts/ai/langfuse-setup experiment.py: with the langfuse profile up, record one live CATEGORICAL v3 score row as a fixture; read stringValue first, then value, and map booleans to the verdicts -> verify: unit test on the recorded row; a BOOLEAN score no longer waits for the deadline
8. recommendations spec and docs/adr/0012: drop `15ms p99` and any other latency number that nobody measures; keep the single round trip, RECS_RETRIEVE_TIMEOUT_MS and the fallback behaviour. Correct the e2e compose README sentence about the 15 ms product default if it no longer fits -> verify: grep for the numbers; the timeout scenarios stay green
9. contexts/ai/modelserve router.py: observe REQUEST_LATENCY in /rerank and /generate for success and error, as /embed does for success -> verify: metric tests for 200, 502 and 503

**Proof.** Red first: the cross-language fixture test (values are nil today), the NULL-instead-of-0 test and the mask test. End to end with the langfuse profile, the mock LLM and one env: ask the assistant a question that contains a phone number, let eval poll, and see a non-zero latency on the A/B dashboard, an empty cost instead of 0, and a masked question in Langfuse.

**Depends on.** Track D merged

**Touches.** contexts/ai/ai, contexts/ai/eval, contexts/ai/langfuse-setup, contexts/ai/modelserve, infra/observability (ab-arms panel), docs/adr/0012, openspec/specs/recommendations, e2e support for eval dashboards

**Risks.** I could not confirm in the SDK docs which fields `mask` covers in Langfuse 4.x; metadata set through propagate_attributes may bypass it, in which case mask in export_trace as well. Several trackers can share one client per public key, so all must pass the same mask. The Langfuse stack is heavy, so record the X-21 row in the same session as the end-to-end proof.

**Decisions**

- Fix every step of the number: write it in Python, parse a numeric string in Go, and keep a missing value as NULL in the daily table. Reason: with only the first two, a missing cost is still shown as 0.
- No price configured means no cost value. Reason: a fake 0 is exactly the bug.
- One mask for all traces, as recommended; callers that already mask keep doing so, because they protect the model call.
- The latency number is dropped, as the owner decided. The timeout default stays 15 ms.
- The two names RECS_SCHEMA_VERSION and RECS_CACHE_SCHEMA_VERSION stay: renaming gains nothing.

## D2. Architecture docs and ADRs say what the code does

Wave 3, size M, approved. Covers C-08, C-10, X-15, X-25, X-26, X-27, X-29, X-30, X-51.

**Goal.** docs/architecture and docs/adr contain no promise that is not built. Files that only repeat or invent facts are gone.

**Corrections**

- Do not edit CONTEXT_MAP.md, because T1 owns it in the same wave. In the ADR-0003 note, say that login throttling is planned as T3. Read contexts/ai/ai/README.md after T7 before adding the tag classifier paragraph.

**Steps**

1. Delete docs/architecture/SECURITY_AND_RELIABILITY.md and DATA_ARCHITECTURE.md. Move the few true facts that are stated nowhere else into ARCHITECTURE.md as short English text (daily 02:00 backup, index rebuild by replay, the parking topics of the search indexer); outbox, retry and DLQ are already there -> verify: each kept sentence was checked against a code or config path; grep over docs/architecture finds no HS256, WAL, Debezium, replication factor 3 or L1/L2 cache
2. Fix every live reference in the same commit: AGENTS.md section 10 (lines 312 and 313 name three of the deleted files), .claude/skills/docs-sync/SKILL.md:25 (the topic catalog becomes CONTEXT_MAP.md and infra/compose/topics.txt) and UI_SYSTEM_DESIGN.md:5 -> verify: `git grep` for each deleted file name has no hit outside the archive, metrics and plans; every relative link in docs/ and .claude/ resolves
3. ARCHITECTURE.md, only what Track D left: Python/JVM becomes Go and Python; 'while mTLS is scheduled' becomes the trigger that ADR-0010 already states (before untrusted workloads share the cluster); 'JWT/cookie is an open extension' goes; Next.js 14 becomes 15; the contract section points to ADR-0021 instead of 0001 -> verify: read against apps/buyer/package.json and the ADR status lines
4. Dated amendment notes: ADR-0002 (the outbox relay is built, see 0009), ADR-0005 (recommendations live in the ai unit, there is no team-reco), ADR-0016 (the task store question is closed), ADR-0003 (the open list is reduced to per-permission ACLs and social login, both not planned; login throttling is S-38), ADR-0010 (trigger wording) -> verify: no decision text changes, only a note and a status line are added
5. UI_SYSTEM_DESIGN.md: remove the token values in the tier diagram and in sections 2A and 2B, and the screen map of section 6; link to packages/web/tokens and docs/frontend/adr/FE-0005. Keep sections 2, 4, 5 (with 5.B) and 7, because code comments, specs and the buyer README cite them. Correct the same orange value in apps/buyer/README.md:125 -> verify: no #ee4d2d and no seller path of the buyer app is left in either file; each cited section number exists
6. OpenSpec change design-tokens-from-package: openspec/specs/ui-design-tokens/spec.md:14 still requires primary DEFAULT #ee4d2d, and its scenario expects rgb(238, 77, 45), while packages/web/tokens gives indigo and the named proof tests only the platform scale. MODIFY the requirement so that the values come from packages/web/tokens, with no values copied -> verify: openspec validate --strict; the named Vitest passes unchanged
7. Delete TAG_CLASSIFIER_AND_FILTER_ENRICHMENT.md after adding one paragraph to contexts/ai/ai/README.md: endpoint, the seller approves, the listing service writes, outbox, search indexes nested `skus` -> verify: grep the file name, zero hits outside the archive
8. e2e/docs/FEATURE_MANIFEST.md: mark it as the adopted convention, delete the auto-generator section and the worked example, name the spec-to-e2e skill, keep the field reference. Delete e2e/docs/examples, which only this document names -> verify: `make -C e2e features-check` is green
9. docs/asdlc/baseline.md: one line that it is a one-time measurement. Track D already rewrites ci.md (no hosted CI, semgrep advisory); the Kev text belongs to C-11 -> verify: no text in docs/asdlc says a human must still mark required checks

**Proof.** Red check: a grep list of the false claims has hits before and none after. End to end: `ci_local.sh specs features repo tests-asdlc` and the README tests of the ai unit are green, and the link check is clean.

**Depends on.** Track D merged; D1 (both edit docs-sync)

**Touches.** docs/architecture/, docs/adr/, docs/asdlc/baseline.md, AGENTS.md, apps/buyer/README.md, openspec/specs/ui-design-tokens, e2e/docs/, contexts/ai/ai/README.md, .claude/skills/docs-sync/SKILL.md

**Risks.** Low. A test may read a doc by path, so grep the names over the tests before deleting. ADR-0012 is left alone, because X-11 in the trust cluster changes it.

**Decisions**

- The two Vietnamese blueprint documents are deleted, not rewritten: they repeat ARCHITECTURE.md and the ADRs
- CONTRACT_VERSIONING_GUIDE.md stays; no point reports it as wrong
- Kev is removed by decision of the owner. T8 change C deletes the code, the gates and the text about them, so this package does not touch decide.py
- Track D already rewrites the first paragraph of ARCHITECTURE.md, ci.md, ONBOARDING.md and AGENTS.md; this package starts from that text

## M5. Cancelled and refunded orders correct the order facts

Wave 3, size L, approved. Covers X-12, X-13.

**Goal.** Seller revenue, platform GMV, buyer reports and the demand forecast count net sales, through append-only compensating facts (ADR-0013).

**Corrections**

- Remove the dependency on a seller time-zone fix; no such package exists. Add dependencies on T5 and M2. Drop the BigQuery column and the parity test, because T5 deletes that driver. Check that features.lock does not change after the PAID filter. Add one BACKLOG line: revenue days are cut at UTC midnight, not Vietnam midnight; do not change it here.

**Steps**

1. OpenSpec change order-facts-corrections: deltas on order-facts, demand-forecast-job (the PAID-only rule), analytics-experiment-reports and the order contract -> verify: validate --strict
2. contracts: OrderCancelled gets repeated OrderLineItemFact items and paid_at. ReturnRefunded gets items, paid_at, goods_amount and cumulative_refunded_amount -> verify: contract tests
3. order: BuildCancelledOutboxRow fills items and paid_at from the claimed order, which already has its items loaded; use PaidAt, because UpdatedAt is the cancel time. In TransitionReturn, always take the order row lock when refunding (today only when the sales outbox is set), load the items, compute the cumulative refund after the update, and pass a context struct to ReturnOutboxBuilder. goods_amount is the value lockOrderGoodsValue returns -> verify: store test, two returns on one order carry cumulative 200000 then 500000, also when run concurrently
4. analytics warehouse: add line_amount BIGINT and recorded_at TIMESTAMP to OrderFactsSchema (DuckDB and BigQuery). PAID rows have line_amount = quantity * unit_price -> verify: schema parity test
5. analytics events: OrderFactsFromEnvelope also handles both events. Cancel: one CANCELLED row per line with -quantity and -line_amount; skip when previous_status is not PAID. Refund: per line, target(x) = floor(line_value * min(x, goods) / goods); the row is -(target(cumulative) - target(cumulative - refund)), and -quantity only on the event that reaches the full goods value. goods_amount <= 0 is a decode failure, never a division. occurred_at is the sale time and recorded_at the event time; event_id is <envelope id>-<index>. Keep buyer_id and seller_id so erasure still finds the rows -> verify: property test, any split of refunds in any order sums exactly to the line value and redelivery adds nothing; test that a correction for an already erased buyer is stored with the pseudonym
6. View order_facts_net, created after the tables in schemaSteps: group by order_id, listing_id, variant_id; sum quantity and line_amount; min(occurred_at); max of buyer_id and seller_id; keep groups with quantity > 0 or amount > 0 -> verify: a fully cancelled order has no row, a partial refund keeps units and lowers the amount, and a correction without its sale has no row
7. Point every reader at the view with line_amount: SellerFunnel orders, both RevenueBreakdown queries, PlatformOrderSummary, RecentOrders, the purchase part of placementPerformance, and the order parts of RetentionCohorts and ExperimentReadout. The view has no event_id and no status: drop the status = 'PAID' filters, and in placementPerformance partition by order, listing and variant. Update the querytest memory repository -> verify: red test for each query, and a grep that no query reads order_facts directly (the export may)
8. forecast: read_paid_series sums PAID, CANCELLED and REFUNDED rows per sale day, floors a day at 0 and drops listings whose net total is 0. The export keeps raw rows -> verify: red pytest, 5 sold and 2 cancelled gives 3 on the sale day, and a fully cancelled listing gets no key
9. featurestore: inputs.py reads order_facts.parquet without a status filter, so correction rows would count as purchases. Add status = 'PAID' to the orders table in the same PR; a correction must not leak into an earlier AS_OF -> verify: pytest, a correction row leaves the features unchanged
10. ADR-0013: the job writes a 14-day horizon (the RPC accepts up to 28), stages 0 to 2 done, restock partly done, drift monitoring not planned, and the open question in Consequences is answered by this change. Leave the two 'restock' comments, which are correct -> verify: docs-sync

**Proof.** Red first: OrderFactsFromEnvelope returns not-ours for OrderCancelled, and RevenueBreakdown still shows the full amount after a cancel. End to end: a paid order of 3 units appears in the seller's revenue; after a cancel, revenue and units return to their earlier values; a second order with a return of 40 percent of its goods value shows 60 percent of its value and all its units. Then the forecast job runs on the export and gives the net units.

**Depends on.** Track D merged; M1 (merge order only: both edit TransitionReturn); The seller time-zone fix (owner decision 7, planned in another cluster) edits the same RevenueBreakdown query: merge one after the other

**Touches.** contracts/platform/order/v1/order.proto, contexts/ordering/order/internal/{events,store}, contexts/analytics/analytics/internal/{events,warehouse,query,export}, contexts/analytics/forecast/forecast/extract.py, contexts/ai/featurestore/featurestore/inputs.py, docs/adr/0013, e2e/, openspec/

**Risks.** Figures for past days go down when an order is cancelled later; sellers may notice. Direct RefundPayment calls are not in the facts (see S-47). ReturnRefunded carries the requested amount, which differs from the applied amount only after such a direct refund. COD orders never enter order_facts, because only OrderPaidEvent creates them; that is an existing gap and is not changed here. If a sale event was dead-lettered, its correction has no effect until the sale is replayed.

**Decisions**

- Use order.events, not payment events: payment, cancel and refund of one order share the topic and key.
- Events carry the lines, so the consumer never reads the warehouse. Sums do not depend on the order of events, so a replay from the DLQ also gives the right net.
- Corrections are booked on the sale day. A later day would show negative revenue and negative demand.
- Money is proportional to the goods value because facts are gross line values while a refund may include shipping or discounts; a full return always nets to exactly 0.
- Units are reversed only when the goods are fully refunded, the same rule as the sold count, because a return does not name items.
- The view is needed in DuckDB only: the query side has no BigQuery implementation.
- Old rows and old events without items are not converted: reset the local warehouse. An event without items is skipped with a warning and the existing decode-failure counter.

## T1. Account email: collect, verify, deliver through notification with a mock sender

Wave 3, size L, approved. Covers S-37.

**Goal.** An account can hold one verified email address, and identity can get a transactional mail delivered without a token or an address ever sitting in Kafka, an outbox row, a DLQ or a log. This is the base for T2.

**Corrections**

- Add infra/gitops/platform/infra/redpanda.yaml to the files and create the new DLQ topic there too; otherwise the topic agreement test fails. Add the units.yaml scope and the service principal in the same PR.

**Steps**

1. OpenSpec change `account-email`: deltas for specs auth, identity-auth-contract, identity-service-runtime, notification-service-runtime, identity-account-deletion, notification-user-erasure, identity-data-export and the context map (new event, no new call direction) -> verify: `openspec validate --strict` and cross_change_check are clean
2. contracts/platform/identity/v1: optional `email` in RegisterRequest; `email`, `email_verified`, `pending_email` in GetMyAccountResponse; AuthService.SetMyEmail(email, current_password), ResendEmailVerification and ConfirmEmail(token); service-only AccountMailService.IssueAccountMail(mail_id) returning purpose, to_address, raw token, expires_at; event AccountMailRequested{mail_id, purpose} with purpose VERIFY_EMAIL (T2 adds RESET_PASSWORD) -> verify: buf lint and generation pass; a test asserts that the event message has no email or token field
3. contexts/identity/identity, next migration after the squashed 0001: users.email, users.email_verified_at, users.pending_email; one table account_mails(id PK, user_id FK, purpose, token_hash UNIQUE NULL, created_at, expires_at, used_at). The address is never copied into account_mails -> verify: migrations_pg_test up and down
4. identity Register (both CreateRegistered and CreateRegisteredWithConsents) and SetMyEmail: normalise and validate the address (trim, lower-case the domain, at most 254 characters, no control characters or line breaks), lock the user row, write pending_email, delete the user's older VERIFY_EMAIL mails, insert the new account_mails row and one outbox row AccountMailRequested on identity.events, all in one transaction. SetMyEmail needs the current password; the old verified address stays in force until the new one is confirmed -> verify: PG tests: a wrong password writes nothing; a failing enqueue rolls everything back; a stolen session without the password cannot change the address
5. Mail cap for SetMyEmail and ResendEmailVerification: one mail per 60 s and 3 per hour per user, counted from account_mails (so SetMyEmail expires old rows and clears their token_hash instead of deleting them) -> verify: test that the fourth request in an hour answers RESOURCE_EXHAUSTED and writes no outbox row
6. store.applyPassword (shared by ChangePassword and ResetPassword in users_pg.go) also clears pending_email and disables the user's open VERIFY_EMAIL mails in the same transaction -> verify: red test: somebody who knew the old password sets pending_email, the owner changes or resets the password, then ConfirmEmail with the earlier link fails and the address is unchanged
7. identity IssueAccountMail: RequireService with new scope `identity.mail`, granted only to service-notification in internal/authz/service_principals.go and declared in serviceOnlyScopes. It locks the user row, mints 32 random bytes with crypto/rand, stores only the hash (replacing the previous hash of the same mail_id) and reads the address from users at that moment. It answers `not deliverable` for an expired, disabled or used mail, a deleted user or a missing pending address -> verify: unit tests for each refusal; a second issue for one mail_id makes the first token invalid; a user principal gets PERMISSION_DENIED
8. identity ConfirmEmail(token): public. One transaction locks the user, claims the token once (24 h life, conditional update as in store.ResetPassword), moves pending_email to email, sets email_verified_at, clears pending_email and disables the user's other verify mails and unused reset tokens -> verify: PG tests for 8 concurrent confirms with one winner, expired, used, and a token of an address that was replaced since; IsPublicRPC and authz coverage_test list the new methods
9. SessionSweeper: also purge account_mails and password_reset_tokens 24 h after they expire (no purge exists today) -> verify: sweep test keeps a live row and deletes an old one
10. contexts/messaging/notification: new internal/mail with a Sender interface and Vietnamese templates per purpose; a separate consumer group `notification.account-mail` with DLQ `identity.events.notification-mail.dlq`; its handler calls IssueAccountMail with the existing identity address and then Sender.Send. The verification mail contains no user-supplied text such as the username, because the address may belong to a stranger -> verify: handler tests: identity down is retried, `not deliverable` is acknowledged without a mail, a malformed event goes to the DLQ, every other identity event type is ignored, and the erasure group keeps moving while mail fails
11. Mock sender as adapter `mail` of the SDK mockdata set (MOCK_DATA=mail in infra/compose/services.yaml; config gains the MockData group): it writes to table mock_mails(id, user_id, to_address, subject, body, created_at). Rows older than 24 h are deleted by a periodic lifecycle task, not only on insert. Without the mock there is no live sender, so Send returns a permanent error that is dead-lettered and logged by mail_id only -> verify: unit test for both modes; a strict ENV with MOCK_DATA refuses to start
12. Erasure and export: store.EraseOne also clears email, pending_email, email_verified_at and deletes account_mails; notification Eraser.Erase also deletes mock_mails; exportAccountDoc gains the email fields -> verify: erasure PG tests in both services find zero rows with the address; an export test shows it
13. edge/gateway/internal/edge/auth.go: forward SetMyEmail and ResendEmailVerification (signed-in, with sid) and ConfirmEmail (public); AccountMailService stays unrouted -> verify: extend unrouted_test.go and the edge auth tests
14. apps/buyer src/lib/analytics/destinations/gtm.ts pageLocationFor: drop the URL fragment on every path. Today only admin paths lose it, so a token in the fragment would be pushed to dataLayer as page_location -> verify: red vitest: pageLocationFor of a URL with a fragment returns no fragment
15. apps/buyer: email field in features/auth/RegisterForm.tsx (required in the form, optional in the RPC); email block with status, change and resend on account/security; page /verify-email that reads the token from the fragment, removes it with history.replaceState before anything else and confirms only on a button press; noindex like the other private pages -> verify: vitest for the form, the block and the page, including that no dataLayer entry or beacon holds the token
16. units.yaml, topics.txt, FEATURES.yaml and unit READMEs follow the new group, DLQ topic and scope -> verify: repo_doctor and features --strict

**Proof.** Red first: an identity PG test that registers with an email and expects one account_mails row plus one AccountMailRequested row whose payload contains neither the address nor a token. End to end on one env with buyer, gateway, identity, notification, postgres and redpanda: register in the browser with an email, read the link from notification_db.mock_mails, confirm, see `verified` on account/security; then erase the account and find the address in neither database. A log scan of both services finds no address and no token.

**Depends on.** Track D merged

**Touches.** contracts/platform/identity/v1, contexts/identity/identity, contexts/messaging/notification, edge/gateway, apps/buyer, packages/web/session (credentials), infra/compose/services.yaml, infra/compose/topics.txt, units.yaml, e2e, docs/architecture (context map)

**Risks.** The Go consumers of identity.events and the ai consumer filter on the event type, so the new type is ignored; confirm the same for recsys/erasure. At-least-once delivery can send the same mail twice, and then only the newest link of that mail works, so the template says to use the latest mail. IssueAccountMail returns a live token to whoever can present the notification principal on the internal network: the same accepted gap as ADR-0010 (S-01). An event handled at the same moment as an erasure can leave a mock_mails row for at most 24 h; it exists only locally. No notice goes to the old address when it is replaced by somebody who knows the password. The e2e UI sign-up steps must fill the new field. The privacy text must name the email address; that wording is in the DPO and legal list.

**Decisions**

- identity publishes an event with only a mail id, and notification calls back to mint the token. Reason: a raw token in Kafka, an outbox or a DLQ is a live secret at rest, and this uses the call direction that already exists (notification to identity).
- One table, without a copy of the address. Reason: less to erase, and a link for a replaced address is disabled in the same transaction that replaces it.
- A password change or reset cancels an unconfirmed address. Reason: otherwise whoever knew the old password could confirm afterwards and take the account back through a mailed reset.
- The email is optional in the RPC and required in the buyer sign-up form. Reason: seeded admins, labelers and API tests have no address, while web users need one for reset.
- Users without an email (all accounts today) add one on account/security with their password. There is no real data, so no backfill. Admins and labelers keep today's handling and get no screen.
- Only a verified address ever receives a reset mail. Reason: a typo at sign-up would otherwise give the account to a stranger.
- The address is not unique across accounts, and nothing looks an account up by email. Reason: a uniqueness error would reveal who has an account; reset is keyed by username.
- The link token travels in the URL fragment and is confirmed by a button. Reason: fragments reach no server log or Referer header, and mail scanners that open links do not consume the token. The analytics code must drop fragments for this to hold.
- No SMTP adapter now; the first real deployment chooses the provider.

## W5. Review moderation moves to the admin app

Wave 3, size M, approved. Covers S-31.

**Goal.** An admin hides a review from the admin app, and the buyer product page has no admin control.

**Steps**

1. Add apps/admin/src/lib/gateway/reviews.ts with listReviews(listingId, rating, cursor) and hideReview(reviewId, reason) over the existing EngagementService RPCs and the engagement client the admin app already has; map errors to status values as reports.ts does -> verify: gateway tests for ok, unauthenticated, forbidden, not_found and unavailable
2. Add the page /admin/reviews?listing=&rating=&page= with the same admin-scope and login guards as admin/cases/page.tsx: a listing id field, a paged review list and a hide dialog with a required reason of 1 to 500 characters. Say in the dialog that hiding cannot be undone. Add the nav item 'Đánh giá' in components/shell/nav.ts -> verify: page tests for a guest, a non-admin, an empty listing and a list; dialog tests for empty reason, 501 characters, pending double click and error; nav tests updated
3. Link to the page from features/admin/ReportRow.tsx ('Xem đánh giá', with the reported listing id) -> verify: component test on the href
4. Rewrite the admin-hide steps in e2e review_integrity_steps.py, which click the hide-review control on the buyer page, to use the admin app; then check the product page as a buyer and the audit row review.hide -> verify: the scenario is green while the buyer control still exists
5. Only then, in a second commit, delete ReviewHideButton.tsx, hideReviewAction, hideErrorMessage, hideReview in lib/gateway/reviews.ts and the isAdmin prop through page.tsx, ReviewSection and ReviewList; replace the e2e step 'every review shows a hide control' with its opposite on the buyer page -> verify: grep for hideReview and the review isAdmin prop in apps/buyer/src is empty; a product page test with an admin session finds no hide-review element
6. Move the admin requirement of review-ui to an admin requirement and state that the buyer app has no moderation control -> verify: openspec validate --strict and features-check

**Proof.** Red: an admin app test that expects the review list and hide dialog. End to end: an admin opens a report, follows the link, hides the review with a reason; a buyer reload no longer shows it, the rating summary drops it, and the audit log has the entry.

**Depends on.** Track D merged

**Touches.** apps/admin/src/{app/admin/reviews,features/admin,lib/gateway,components/shell}, apps/buyer/src/features/review, apps/buyer/src/lib/gateway/reviews.ts, apps/buyer/src/app/(shop)/listing/[id]/page.tsx, openspec/specs/{review-ui,review-moderation}, e2e/

**Risks.** HideReview cannot be undone from any screen. Reports target listings only, so an admin finds a review through its listing. The new admin page must not log reviewer ids.

**Decisions**

- No backend change: ListReviews and HideReview exist, and the gateway already requires the admin scope for HideReview.
- Add first, delete second, as separate commits in one change, so the feature never disappears.
- No unhide here. It needs a new RPC, a new fact, and changes in analytics and the feature store, which count review_hidden as final (see P1-13).

## W6. Listing batch read, newest-first feed and home order

Wave 3, size M, approved. Covers X-32, X-36, P2-Q25.

**Goal.** Screens load listing cards with one call instead of one per card, the home feed really is the newest products, and the personal row sits near the top.

**Corrections**

- Depends on W2 and W3 change A, which edit the same seller marketing and buyer notification pages. Merge before T6, which edits listing.proto and the listing service next.

**Steps**

1. Add ListingService.BatchGetListings(ids) in contracts, at most 100 ids, else INVALID_ARGUMENT. The handler in contexts/catalog/listing/internal/rpc uses the same listing.read check as GetListing, the existing store GetByIDs, and canSeeNonPublished and toWireFor per row. It keeps request order, returns a repeated id once, and omits unknown and hidden ids. It leaves description empty and says so in the proto comment -> verify: rpc tests for a mixed set, another seller's draft omitted, owner sees own draft, 101 ids, empty list, repeated id, description empty
2. Forward it in edge/gateway/internal/edge/listing.go as a public read like GetListing -> verify: forwarder and policy tests; an anonymous call works and the unrouted-RPC guard passes
3. Add getListings(ids) to the buyer and seller src/lib/gateway/listings.ts: remove duplicates, make no call for an empty list, split into chunks of 100, return a Map -> verify: unit tests for empty input, 101 ids and a stale session fallback
4. Replace the per-id loops in the buyer search.ts, recommendations.ts, favorites/page.tsx, shop/[id]/page.tsx, notifications/page.tsx, features/ads/data.ts and RecentlyViewedRow.tsx, and in the seller ads, shop and marketing pages. Keep each screen's order, filters and failure behaviour -> verify: each test asserts one batch call and no GetListing call for a page of results
5. ListListings: order by created_at DESC, id DESC with an opaque cursor that carries both at full microsecond precision; a malformed cursor gives INVALID_ARGUMENT; add an index on (status, created_at DESC, id DESC). The shared queryPage helper builds an id cursor and also serves ListByOwner, which keeps its id order, so split the cursor out. Change the in-memory store in storetest the same way -> verify: Postgres test with equal timestamps pages without gaps or repeats; the newest listing is first; ListMyListings tests stay green
6. Home page: move RecommendationsRow directly after FlashSaleBlock, title FeedBlock 'Sản phẩm mới' and rename its link 'Xem thêm gợi ý' to 'Xem thêm sản phẩm'; change the order in ui-discovery and the sponsored-slot scenario and feature entry that quote 'Gợi ý hôm nay' -> verify: home page test on block order; an empty recommendation answer still renders no heading
7. packages/web/template lib/products.ts uses the batch call for search hits; remove rows G2 and G7 from docs/frontend/gaps.md and adjust gaps.test.mjs in the same commit -> verify: template tests and gaps test

**Proof.** Red: the search gateway test expects 1 listing call for 20 hits and sees 20 today; a store test with a newer listing that has a smaller id expects it first and gets it last. End to end: a new listing appears first in 'Sản phẩm mới'; search, favourites and the shop page still show the right cards.

**Depends on.** Track D merged

**Touches.** contracts/platform/listing/v1/listing.proto, contexts/catalog/listing/internal/{rpc,listing,store}, edge/gateway/internal/edge/listing.go, apps/{buyer,seller}/src/lib/gateway, apps/buyer/src/features/{home,ads}, apps/buyer/src/app/(shop), apps/seller/src/app/seller/{ads,shop,marketing}, packages/web/{template,scripts}, docs/frontend/gaps.md, openspec/specs/{ui-discovery,listing-read-visibility}, e2e/

**Risks.** One failed batch now loses all cards where one failed call lost one card, so keep the per-screen catch. The new order changes which listings e2e scenarios find on the first feed page. Search still resolves through the listing service, so a stale index hit is dropped as before.

**Decisions**

- Batch read instead of title and price in SearchHit: it stays right when the index lags, and ten screens use it.
- The batch answer has no description. Listing descriptions have no length limit, so a few huge ones could push one answer over the gRPC size limit and empty a whole page of cards. No card shows the description.
- Q25 depends on X-36. The feed is described as new products, but ListListings orders by id today, so renaming it alone would make a false claim.
- The order becomes newest-first for every caller; no sort parameter, since no caller needs id order.
- The row move is a plain change, not an experiment: there is no traffic to measure.
- The steps can go out as two changes: batch read, then order and home page.

## M6. Small order fixes for sellers and buyers

Wave 4, size M, approved. Covers X-44, P1-35, P1-36, P2-SC-BUNDLEVIEW.

**Goal.** Notifications say only what is known, a late seller is reminded once, and bundles and shared checkouts are visible.

**Corrections**

- Depends on M2 and also follows M5 in the order service. Its order migration takes the next number after M2.

**Steps**

1. OpenSpec change order-visibility-fixes with deltas on notification-order-work, order-lifecycle-guards, ui-orders and ui-seller -> verify: validate --strict
2. notification buildOrderNotification: leave out 'Mã vận đơn' when the tracking code is empty or blank (snapshot team-notification/internal/events/order.go:96-97); the body must not become empty -> verify: red test with an empty code
3. order: migration for orders.ship_reminder_sent_at and an index; pass remindLateShipments in SweepLifecycle for Paid orders and Pending COD orders whose ship_by has passed (both get ship_by, at payment or at placement), excluding sellers with seller_enforcement.banned. Stamp and write the new event OrderShipReminder(order_id, seller_id, ship_by) in one transaction, as MarkReminderSent does -> verify: Postgres test, two replicas send one reminder; shipped, cancelled and banned-seller orders get none
4. notification: OrderShipReminder tells the seller, type ORDER, link /seller/orders/<id> -> verify: handler test; payment and analytics ignore the new type
5. apps/seller OrderDetailView: show a bundle tag and the bundle discount per line, from OrderItem.bundle_id and bundle_discount, mapped in the shared order view. The packing slip page (/seller/orders/print) renders the same component, so it needs no separate change -> verify: vitest with a mixed order on both pages; the discounts and total add up
6. apps/buyer order list: when two or more listed orders share a checkout_id, show a shared-checkout label on each -> verify: vitest, a single order has no label

**Proof.** Red first: the empty tracking code test. End to end: ship without a number and read the notification; let ship_by pass (60s in the e2e overlay) and see one seller notification after two sweeps; buy a bundle and see the tag on the seller order.

**Depends on.** Track D merged; M2 (needs its seller_enforcement table; also the same sweep and notification file)

**Touches.** contracts/platform/order/v1/order.proto, contexts/ordering/order/internal/{order,store,events}, contexts/messaging/notification/internal/events/order.go, packages/web/contract, apps/seller/src/features/seller/OrderDetailView.tsx, apps/buyer/src/features/order, e2e/, openspec/

**Risks.** Low. The label groups only the orders on the current page of the list.

**Decisions**

- Late shipment: remind once, no automatic cancel. The buyer can already cancel a Paid order, so nobody is stuck.
- Not built from P1-35: carrier delivered signal, return windows per category, preferences for new notification types. No carrier integration exists.
- Not built from P1-36: shipping method choice and server-side cart selection. Real payment is parked under P2-Q29.

## T2. Password reset by email, with the screens

Wave 4, size M, approved. Covers S-37.

**Goal.** A user who forgot the password can set a new one through a mailed link, and the public request reveals nothing about which accounts exist.

**Corrections**

- Add a buf.yaml ignore_only entry for identity.proto with the field-deletion rule, because reset_token and expires_at are removed. Remove PASSWORD_RESET_EXPOSE_TOKEN also from the identity FEATURES.yaml, README and logs_test.go; the .env.example line may need the owner, because a hook blocks that file.

**Steps**

1. OpenSpec change `password-reset-by-email`: MODIFY in spec auth `Unknown usernames are indistinguishable at login and password reset` (the answer no longer depends on a lookup, a lookup error is no longer returned to the caller, and expose-token is gone); MODIFY the PASSWORD_RESET_EXPOSE_TOKEN text in deploy-runtime and identity-service-runtime -> verify: validate --strict
2. contracts: RequestPasswordResetResponse becomes empty (drop reset_token and expires_at); add purpose RESET_PASSWORD; ResetPassword keeps its shape; adjust the contract test that names the fields -> verify: buf generation; no caller reads the removed fields
3. identity rpc/auth.go RequestPasswordReset: refuse an empty username or one longer than 256 bytes, put the rest on a bounded in-process queue (1,000) and answer at once, before any lookup. A full queue answers RESOURCE_EXHAUSTED for everybody -> verify: red test with a blocking repository: the RPC returns before the lookup for a known, an unknown, a deleted and an email-less account, with byte-equal responses
4. Queue worker as a lifecycle component: look the user up; continue only for a non-deleted account with a verified email and fewer than 3 reset mails in the last hour; then insert account_mails(purpose RESET_PASSWORD, 15 min life) and AccountMailRequested in one transaction. Logs carry counts only, never the username. Drain the queue at shutdown -> verify: unit tests for each skipped case, the cap, and a transient database error that is retried
5. IssueAccountMail for RESET_PASSWORD writes the hash to password_reset_tokens (new column mail_id UNIQUE, upsert replaces the earlier hash) in the same transaction that locks the user, with the expiry of the mail, not a new 15 minutes. It sends only to the address verified at that moment. store.ResetPassword stays the single claim point -> verify: the existing TestResetPasswordTx* tests stay green (single use, concurrency, revokes every session, kills other tokens); a reset mail issued after its 15 minutes is refused
6. identity ResetPassword: look the token hash up before running bcrypt, because the RPC becomes public at the edge and an unknown token must not cost a hash -> verify: test with a counting hasher: unknown, used and expired tokens run no bcrypt
7. Remove config.PasswordReset, WithExposeResetToken, the variable in .env.example and their tests -> verify: zero-hit grep for PASSWORD_RESET_EXPOSE outside openspec archive and plans
8. edge/gateway/internal/edge/auth.go: add the two missing forwarders RequestPasswordReset and ResetPassword as public calls behind the existing per-IP rate limit. Today the edge does not route them at all. Add both and ConfirmEmail to the public list in identity authz -> verify: edge test through the real mux, red with `unimplemented` before
9. apps/buyer: link `Quên mật khẩu?` in LoginForm; page /forgot-password that asks for the username and always shows the same confirmation, which also names the case `no verified email: contact support`; page /reset-password that reads the token from the fragment, removes it with history.replaceState, and posts it with the new password. Expired, used and unknown links show one message with a link to ask again. Success goes to the login page without signing in -> verify: vitest for all states; a test that no beacon or dataLayer entry contains the token, with analytics consent granted
10. apps/seller login page: the same link, pointing at the buyer app -> verify: vitest
11. Rewrite the grpcurl steps of e2e password_reset_privacy_steps.py to go through the gateway -> verify: the scenarios pass

**Proof.** Red first: an e2e scenario calls RequestPasswordReset through the gateway and gets `unimplemented` today. End to end: a buyer with a verified email and two browser sessions asks for a reset, opens the link from mock_mails and sets a new password. Both old sessions fail on their next refresh, their access tokens are refused at the gateway, a handoff code made before the reset cannot be redeemed, the old password fails, the new one works, and the link fails the second time. A second scenario compares the response for an unknown username with the known one and finds no new mock_mails row.

**Depends on.** T1

**Touches.** contracts/platform/identity/v1, contexts/identity/identity, contexts/messaging/notification (template), edge/gateway, apps/buyer, apps/seller, e2e

**Risks.** A crash loses queued requests; the user asks again, which the screen says. Suspended and banned users can reset, but login still refuses them. A stranger who knows a username can trigger up to 3 mails an hour to its owner; the owner is not locked out, because every one of those links works. The server accepts passwords of 4 characters; that is out of scope here and worth one owner line.

**Decisions**

- Answer before the lookup instead of adding a dummy insert. Reason: it removes the timing difference by construction.
- The queue is in memory, not a table. Reason: a table would store whatever strangers type, including emails and passwords.
- No sign-in after a reset. Reason: possession of a mailbox should not also hand out a session, and login already handles status checks.
- Reset is asked by username only; there is no `forgot username` flow until someone needs it.
- The 15-minute life, single use and revocation of every session already exist in store.ResetPassword and are kept as they are.

## T6. Seller uploads and moderation: pinned KYC documents, bounded images, a decision notice

Wave 4, size M, approved. Covers C-02, C-03, P1-14.

**Goal.** The reviewer approves the same file the seller submitted, nobody can upload an unlimited image, and a seller hears about a moderation decision.

**Steps**

1. Change A `kyc-document-pin`: contexts/identity/verification objects.Info gains ETag, read from the HEAD response in Minio.Stat and in the fake; kyc_documents gains etag; verifyObjects hands the ETag of each grant to submitTx.insertDocuments; an empty ETag fails the submit -> verify: store and objects tests
2. The document URL RPC for a reviewer and the approve path (Review and ReviewWithReason) call Stat again for every document and compare; a difference or a missing object answers FAILED_PRECONDITION with reason DOCUMENT_CHANGED, and an unreachable storage refuses the approval. Reject stays possible -> verify: red test: PUT a second file of the same size and type to the still valid upload URL after submit, then open and approve: both succeed today
3. apps/admin KYC screen shows that the document changed and offers only rejection -> verify: vitest
4. Change B `listing-image-size-limit`: GetImageUploadUrlRequest gains size_bytes; contexts/catalog/listing GetPresignedUploadURL signs content-length next to content-type and host, as Minio.PresignPut in verification does; 1 byte to 10 MB, otherwise INVALID_ARGUMENT -> verify: unit tests for 0, 10 MB and 10 MB + 1
5. apps/seller features/listing/actions.ts and lib/gateway/listings.ts send the file size and check 10 MB before asking for a URL; the shop banner upload uses the same path -> verify: vitest; the two e2e upload step files and listing_service.py send the size
6. Change C `listing-decision-notice`: contexts/messaging/notification handleListingChanged reads status and moderation.decided_at from ListingChanged. For PUBLISHED, REJECTED and BANNED with a decided_at newer than the one in new table listing_decision_seen(listing_id PK, decided_at), create one SYSTEM notification for seller_id with the reason text and a link to /seller/<id>/edit. Skip reason seller_enforcement; delete the row when the listing is deleted -> verify: red test: a BANNED decision gives one notification; the same event replayed, a later price edit and a system hold give none

**Proof.** Red tests as above. End to end: a seller submits a KYC document, overwrites it through the first URL, and the admin cannot approve it. An 11 MB image is refused by the API, and a PUT whose length differs from the signed one is refused by MinIO. An admin bans a listing and the seller sees one notification with the reason.

**Depends on.** Track D merged

**Touches.** contexts/identity/verification, contexts/catalog/listing, contexts/messaging/notification, contracts/platform/listing/v1, apps/seller, apps/admin, e2e

**Risks.** An overwrite between the check and the reviewer's download is possible until the 15-minute grant ends; the second check at approval covers it. The ETag must be stable across HEAD calls under the bucket's encryption, so prove it against the real MinIO and not only the fake. The public copy of moderation data leaves out the note, so the notice carries only the reason code text.

**Decisions**

- Compare ETags (option a). Reason: smallest change; copying or versioning adds storage and more to erase.
- 10 MB for images, as recommended. The other defaults of that change (10,000 cap, price ceiling 1e12, title 200) stay as built.
- Of the P1-14 list only the decision notice is built. A REJECTED listing already has a way back by editing. The BANNED appeal, reports on shops, reviews and chat, block-user, case assignment, image scan, split admin role and admin MFA leave the backlog until someone asks.
- Three separate OpenSpec changes; each merges alone.

## T8. Remove half-built AI parts and record accepted decisions

Wave 4, size M, approved. Covers S-64, C-12, X-24, P2-TP-CONSUMER, C-11, P1-29, X-22, P1-11, S-44, S-34.

**Goal.** Code, gates and jobs that nobody uses are gone, and each accepted risk is stated once where a reader looks for it.

**Corrections**

- 2026-12-24: change B (finetune serving half) is built on fix/leftovers-all by the Track D session. Once that PR is merged, skip it here.
- Move the last step (accepted decisions in the audit, order and gateway READMEs) to D6. Keep changes A, B and C as three PRs. Change C is approved: the owner decided on 2026-12-23 that Kev will not be run. Update VERIFIED BY lines in the same PR, because D3's gate is active by then.

**Steps**

1. Change A `remove-ai-scaffolding`, completions: delete app/modules/business/completions, app/api/v1/completions, its factories in bootstrap/services.py and application.py, evals/completions_smoke.jsonl, the tests of the module and the docs. Tests of shared behaviour that use the route (HTTP middleware, stream disconnect, telemetry, application wiring) move to a small test-only route instead of being deleted. Point `make eval` at the assistant cases (evals/assistant_l1.jsonl, which runs with --min-score 0 today, and assistant_grounding.jsonl) with a deterministic threshold above 0; MODIFY `The eval gate runs the deterministic cases` in llm-inference-resilience -> verify: `make eval` fails when one case is broken on purpose; ci_local eval job green
2. Same change, RAG: delete transport/grpc/servicers/search.py, the listing_indexer consumer with its addon and DLQ topic, the rag addon and module, RAG_* settings, the kafka pieces only they use, the entries in units.yaml, infra/compose, e2e/compose (standing and preview), infra/gitops/tests/local-only-keys.yaml and pyproject.toml, and their tests, features and e2e scenarios. Spec deltas: remove ai-listing-index, modify ai-assistant, ai-assistant-grounding and flag-trim where they name RAG. Keep the assistant's `kho sản phẩm` fallback reply, which is only named after RAG -> verify: grep RAG_ENABLED and listing_indexer is empty outside history; the assistant e2e still gets its cards from search
3. Change B `trim-finetune-serving`: delete package.py, optimize.py, serve_analyzer.py, serve/{triton,local,deploy_sagemaker}.py, config/serving.yaml, their CLI subcommands, their paths and config classes, the entries in tests/test_import_hygiene.py and in e2e test_pft_import.py, the docs and the spec requirement; keep perf/, which does not import them; set suspend: true on the finetune CronJob and say in the README that it is a learning project -> verify: finetune suite; manifest test
4. Change C, tooling: delete tools/asdlc/decide.py with engines.py, check_gates.py and kev_eval where only it uses them, tools/gates, the kev block in asdlc.config.yaml, metrics/kev-eval, and the decide.py step in the initiative-plan, initiative-build and feature-run skills, in .claude/agents (feature-reviewer, spec-quality-reviewer, task-reviewer), AGENTS.md, README.md, docs/ONBOARDING.md, metrics/README.md and docs/asdlc; the LLM reviewer verdict stays the gate -> verify: asdlc_config --check, the tools tests, ci_local, and a grep for decide.py and gates/ outside plans
5. docs/adr/0011: mark stages 1 to 3 as not planned until a real quality test needs a model; delete the two stale gap lines in the modelserve README -> verify: docs-sync
6. Record accepted decisions, one line each: audit README (a retry may write a duplicate audit row), order README and spec (order.read is for service principals, no role holds an order.write scope; users are checked by ownership and the admin scope), gateway README (the rate limit and denylist are per replica; put a coarse limit at the ingress when there are two) and remove the wrong ADR-0010 TODO -> verify: docs-sync

**Proof.** This package removes code, so the red check is a list of names that must have zero hits outside openspec archive and plans, run before and after. End-to-end proof: ai, finetune and tools suites, `ci_local.sh`, and the assistant and recommendation e2e groups in an env without the RAG collection.

**Depends on.** Track D merged; T7 for change A only (both edit contexts/ai/ai bootstrap)

**Touches.** contexts/ai/ai, contexts/ai/finetune, contexts/ai/modelserve (docs), infra/compose/services.yaml, infra/compose/topics.txt, infra/gitops/platform/finetune, infra/gitops/tests, units.yaml, tools/asdlc, tools/gates, metrics/kev-eval, .claude/skills, .claude/agents, docs/adr/0011, docs/asdlc, contexts/audit/audit, contexts/ordering/order, edge/gateway (READMEs), e2e

**Risks.** Qdrant itself must stay: recommendations use it. Track D edits decide.py (DEFAULT_ROUTES) and moves gates, so do not start before it is merged. Risk routing in asdlc.config.yaml is used by other tools and must survive. The finetune registry pieces used by packages/python/modelregistry must survive. The proto SearchService stays, because search serves it.

**Decisions**

- Remove RAG in the AI service instead of only switching it off. Reason: no product path reads the collection, and the assistant already uses search.
- Remove Kev. Reason: thresholds are placeholders, no run has ever produced a decision, and the calibration needs a machine nobody plans to use.
- Finetune training stays as a learning project with a suspended schedule; its unported serving half goes. Git keeps the history.
- The order scopes are documented, not enforced, against the report's pick. Reason: no user role holds such a scope and ownership is already checked, so enforcing it would mean new scopes on every role for no extra protection.
- Duplicate audit rows on a retry are accepted.
- Changes A, B, C and the documentation lines are separate and each merges alone.

## T3. Account follow-ups: login back-off, automatic lift of suspensions, display name

Wave 5, size M, approved. Covers S-38, P1-06, S-15.

**Goal.** Password guessing against one account slows down, an expired suspension ends without a login, and no screen shows a piece of a user id or a login name as a person's name.

**Steps**

1. Change A `login-backoff-and-suspension-lift`: spec deltas for auth (removes `No account lockout is introduced` and widens the audit-only wording of the client context) and login-enforcement (lift at login or by the sweep) -> verify: validate --strict
2. identity migration: login_throttle(username_hmac PK, failures, last_failed_at, blocked_until) and a partial index on users(status_until) WHERE status = 'suspended' -> verify: migration test
3. AuthService.Login: before bcrypt, read the row keyed by HMAC of the trimmed, submitted username. The key is derived from the existing REFRESH_TOKEN_HMAC_SECRET with its own label, so there is no new secret. After 5 failures within 15 minutes, block for 1 s doubling to 30 s and answer RESOURCE_EXHAUSTED; attempts during a block neither count nor extend it. The counter is one atomic upsert. Success deletes the row, and so does a completed password reset. Unknown usernames take the same path. A client IP with a successful login of that account in login_history within 30 days skips the delay -> verify: tests that known and unknown usernames give the same sequence of codes; parallel failures are all counted; a blocked owner on a known IP still signs in; the correct password from a new IP works once the block ends
4. SessionSweeper: purge throttle rows older than 24 h, and call a new AuthService.LiftExpiredSuspensions(now, batch) that lists due users and runs the existing LiftExpiredSuspension with statusEvent `suspension_expired` for each. One failing user does not stop the others. The sweep runs every hour, so a lift can be up to one hour late -> verify: red test: a user suspended until one second ago becomes active after one tick with exactly one UserStatusChanged, also when a login races it; a user banned in the meantime stays banned
5. apps/{buyer,seller,admin} login actions map RESOURCE_EXHAUSTED to `Bạn thử sai nhiều lần, vui lòng đợi vài giây rồi thử lại` -> verify: vitest
6. Write in the identity README that sign-up reveals taken usernames, and that this is accepted -> verify: docs-sync
7. Change B `user-display-name`: users.display_name nullable (1 to 40 characters, no control characters); optional in RegisterRequest; AuthService.UpdateMyProfile(display_name), forwarded by edge/gateway for signed-in users; returned by GetMyAccount -> verify: rpc and edge tests
8. ProfileHandler.GetPublicProfiles returns display_name and never the username; empty stays empty. Its only caller today, notification internal/names, already falls back to its neutral label on an empty name. EraseOne clears the column; the data export includes it -> verify: red test: an account without a display name must not expose its username; a chat notification from such a sender uses the neutral label
9. contexts/community/engagement rpc/reviews.go CreateReview and contexts/messaging/chat rpc/chat.go SendMessage: replace `User `+uid[:6] with a lookup through GetPublicProfiles (300 ms limit); on empty or error use `Người mua` or `Người dùng`. Add service principals for both with scope identity.read, UPSTREAM_IDENTITY_ADDR in compose and Helm, the network policy entries, and both calls in units.yaml and the context map -> verify: handler tests with name, without name and with identity down; a grep for `"User " +` in Go code is empty
10. apps/buyer: optional field at sign-up, and edit on the account page -> verify: vitest

**Proof.** Change A red test: ten wrong passwords in a row all answer `unauthenticated` today. End to end: the back-off through the gateway, and a suspended seller whose listings return after the sweep with no login. Change B end to end: a buyer sets a name, writes a review and a chat message, and both show it; a buyer without one shows the neutral label; the erased buyer's name is gone from both.

**Depends on.** Track D merged; T1 for the account screen (change B only)

**Touches.** contexts/identity/identity, contexts/community/engagement, contexts/messaging/chat, contexts/messaging/notification (tests), contracts/platform/identity/v1, edge/gateway, apps/buyer, apps/seller, apps/admin, infra/compose/services.yaml, infra/gitops/services, units.yaml, docs/architecture (context map), e2e

**Risks.** An attacker who retries without pause can keep an owner on a new IP waiting, because each new failure starts another 30 s block; a known IP and a completed reset are the ways out, and this is written in the README. x-client-ip is documented as audit only; here it can only skip a delay, never grant access. The three web apps must forward the client IP and be listed in TRUSTED_PROXIES, or their users share one address. Two new calls into identity add load on writes, so they fail open to the neutral label. e2e scenarios with many wrong passwords need distinct usernames.

**Decisions**

- Back-off capped at 30 s, not a lock. Reason: a lock lets anybody shut an account.
- The throttle key is the submitted name, hashed. Reason: keying on the user row would show which names exist, and people type passwords into the username field.
- Enumeration at sign-up is accepted and written down, as recommended.
- Names are copied at write time, as today. Reason: the erasure code of both services already rewrites those copies.
- Two OpenSpec changes in one package because both live in identity; either can merge alone, and change A needs neither T1 nor T2.

## W4. Voucher refusals as stable codes with Vietnamese text

Wave 5, size S, default. Covers C-05.

**Goal.** A buyer never sees English text or a raw code when a voucher is refused, in the cart dialog or at checkout.

**Corrections**

- Run after M6 and before M7: it edits order.proto comments and the promotion voucher package that M7 trims next.

**Steps**

1. Define one closed set of reason constants in contexts/growth/promotion/internal/voucher/voucher.go and use them in ValidateAndReserve, Preview, check, validateWindow and validateRemaining: VOUCHER_CODE_REQUIRED, VOUCHER_NOT_FOUND, VOUCHER_INACTIVE, VOUCHER_NOT_STARTED, VOUCHER_EXPIRED, VOUCHER_MIN_SPEND, VOUCHER_QUOTA_EXHAUSTED, VOUCHER_WRONG_SELLER, VOUCHER_RESERVATION_REQUIRED, VOUCHER_RESERVATION_RELEASED, plus the existing VOUCHER_NOT_ELIGIBLE and VOUCHER_PER_USER_LIMIT -> verify: voucher_test.go tables expect codes; one test asserts that every refusal is in the set
2. Give the order service's own reasons codes in contexts/ordering/order/internal/order/redemption.go: VOUCHER_UNAVAILABLE, VOUCHER_NOT_APPLICABLE, VOUCHER_WRONG_SLOT, and VOUCHER_INVALID for an empty upstream reason; pass promotion codes through unchanged in PreviewCheckout -> verify: preview_test.go and redemption_test.go
3. Document the closed set on ValidateAndReserveResponse.reason, the preview response and the order voucher quote in contracts; no field changes -> verify: buf lint and buf breaking pass
4. Add voucherReasonText(reason) in apps/buyer/src/domain, one Vietnamese text per code and 'Mã giảm giá không hợp lệ.' for anything unknown; use it in features/voucher/VoucherModal.tsx (field error and toast) and features/order/VoucherModal.tsx. features/voucher/actions.ts returns VOUCHER_CODE_REQUIRED instead of its own Vietnamese sentence, or the map would hide it -> verify: a table test over all codes; an unknown reason never appears as text
5. Change every spec that fixes today's text: promotion-admin-vouchers (V28b), frontend-quality ('a voucher preview reason is still shown as written'), voucher-scope, voucher-reservation-integrity, voucher-per-user-limits and order-multishop-checkout ('vouchers unavailable') -> verify: grep for each old string is empty in specs, code and e2e outside history; openspec validate --strict and features-check with the renamed tests

**Proof.** Red: VoucherModal test with VOUCHER_EXPIRED expects 'Mã giảm giá đã hết hạn.' and today shows the raw value. End to end: one expired voucher and one below minimum spend, each refused in the cart dialog and at checkout with Vietnamese text.

**Depends on.** Track D merged

**Touches.** contexts/growth/promotion/internal/voucher, contexts/ordering/order/internal/order/redemption.go, contracts/platform/{promotion,order}/v1, apps/buyer/src/domain, apps/buyer/src/features/{voucher,order}, openspec/specs/{promotion-admin-vouchers,frontend-quality,voucher-scope,voucher-reservation-integrity,voucher-per-user-limits,order-multishop-checkout}, e2e/

**Risks.** Many Go tests, web tests and six specs quote the old strings. Promotion, order and buyer images must be rebuilt together.

**Decisions**

- Codes replace the text in the existing reason field; no second field and no fallback for the old text, because nothing is in production.
- 'inactive' becomes VOUCHER_INACTIVE so that all codes have one form.
- Two codes already exist (per-user limit and not eligible) and reach the buyer raw today; the same map fixes them.
- The refusal at order placement needs no work: it already carries VOUCHER_REJECTED and the buyer app has a Vietnamese text for it.

## W7. Search: match without accents, one engine for saved searches, product structured data

Wave 5, size M, approved. Covers P1-53, S-56.

**Goal.** 'dien thoai' finds 'Điện thoại', a saved search gives the same results as the search page, and product pages describe themselves to search engines.

**Corrections**

- Depends on W5 for the product page. Fill the folded fields through the normal document write or copy_to, not through PartialUpdate, which D5 deletes.

**Steps**

1. contexts/catalog/search/internal/index/mapping.go: add a folding analyzer (standard tokenizer, lowercase, asciifolding) and folded versions of title and description next to the present fields; the title also needs a folded prefix form for suggestions -> verify: OpenSearch integration test creates the index; 'dien thoai' and 'điện thoại' both find 'Điện thoại', and 'do' finds 'đỏ'
2. Query exact and folded fields in Search (internal/index/search.go), with the exact title weighted higher, and in Suggest -> verify: with 'bàn' and 'bán' listings the query 'bàn' ranks the exact match first; existing ranking, filter and hybrid tests stay green
3. Document the reset in the search README: stop the indexer, copy the index to a temporary one with _reindex, delete it, let EnsureIndex create it with the new mapping, copy the documents back, start the indexer. This keeps stock, sales, rating and version fields without a replay. Reseeding local data is the short alternative -> verify: do it once on the local stack; document count, stock, sold_count and rating match the values before
4. Extract the engine call of SearchListings into one helper that returns the result and the model version; RunSavedSearch calls it with the stored query, filters and min_rating, from 0, and an unspecified mode and sort -> verify: attribution_test.go expects a saved search to report the mode that ran, and the same ids as SearchListings for the same query and filters; the no-engine case stays lexical; permission and visibility tests stay green
5. Update the 'A saved search run reports lexical' scenario in search-attribution and the matching e2e scenario -> verify: openspec validate --strict and features-check
6. apps/buyer listing/[id]/page.tsx: render one application/ld+json Product block with name, description, image, URL, price, VND and availability; add aggregateRating only when review_count is above 0; escape '<' in the JSON -> verify: page tests for in stock, out of stock, no reviews, and a title that contains '</script>'

**Proof.** Red: an index integration test runs the lexical search 'dien thoai' and gets 0 hits today; a saved search with hybrid available reports lexical@v1 today. End to end: type 'dien thoai' in the search bar and see the suggestion and the result; the product page holds one valid Product block.

**Depends on.** Track D merged

**Touches.** contexts/catalog/search/internal/{index,rpc}, contexts/catalog/search/README.md, apps/buyer/src/app/(shop)/listing/[id], apps/buyer/src/lib/seo.ts, openspec/specs/{search-query-correctness,search-attribution,seo-metadata}, e2e/

**Risks.** Folding joins words that differ only by tone, so ranking must favour exact text. Whether search_as_you_type accepts the folded form as a subfield was not checked; if it does not, use a separate top-level field filled by copy_to. The indexer writes by scripted update, so check that the new fields are filled on every write path. An index that was not recreated has no folded fields: search then works as today, without accent matching.

**Decisions**

- Built-in asciifolding, no Vietnamese analysis plugin, so the OpenSearch image does not change.
- Copy with _reindex instead of replaying five projection topics: replay needs every consumer group moved back and topics that still hold all history, and the README warns that a full replay can bring back purged listings.
- Learning to rank, zero-result rewriting and top-rated sort from P1-53 are not built.
- RunSavedSearch has no caller in the web apps today. The fix is small and removes a second search path.

## M4. A seller in debt cannot delete the account

Wave 6, size S, approved. Covers P2-TL-DEBT.

**Goal.** Account deletion is refused while the seller's wallet is negative.

**Corrections**

- Run after T3, not directly after M3, because both edit identity. No migration is needed.

**Steps**

1. OpenSpec change wallet-debt-blocks-deletion: extend scenario PAY-4 in payment-payout-obligations (available_balance stays 0, debt_balance is 50000), the message shape in trust-legal-contract, and the identity account-deletion spec -> verify: validate --strict
2. contracts: GetPayoutObligationsResponse.debt_balance = 4, a positive amount or 0; update the shape pinned in trust_legal_compat_test.go:280 -> verify: contract test
3. payment: PayoutObligations gets Debt = max(0, -balance) from the raw ledger sum, not from Withdrawable (snapshot team-payment/internal/store/obligations.go:20-29), also in the fake store -> verify: red store test with balance -50000
4. identity: carry the field in upstream.PayoutObligations and add the category 'wallet debt' in obligationCategories, which both the request and the erasure sweeper use -> verify: tests for the request and for a debt that appears during the waiting period
5. Show the new category wherever the deletion screen explains a refusal; the message has no amount. Add the category to the e2e helper account_deletion_support.py, with a pattern that does not also match 'wallet balance' -> verify: vitest

**Proof.** Red first: obligationCategories returns nothing for a balance of -50000. End to end: extend account_deletion_obligations.feature: a seller is paid, withdraws after the hold, an admin completes the payout, then the order is refunded; the deletion request fails and names the debt without an amount.

**Depends on.** Track D merged; M3 (the end-to-end scenario needs a completed payout; both also edit payment.proto)

**Touches.** contracts/platform/payment/v1/payment.proto and descriptor tests, contexts/payment/payment/internal/{store,payment,rpc}, contexts/identity/identity/internal/{identity,upstream}, apps/buyer/src/features/privacy, e2e/, openspec/

**Risks.** There is no way to repay a debt except new sales, so a banned seller in debt cannot delete the account without a manual correction. The privacy reviewer must confirm that keeping the account for an open debt is acceptable.

**Decisions**

- A separate field rather than a negative available_balance, so existing readers keep their meaning.
- No repayment or write-off feature: nobody needs it while money is mock.

## M7. Remove unused promotion events and close small leftovers

Wave 6, size M, approved. Covers S-40, P1-39, P1-40, P1-54, S-12, P1-37, X-33.

**Goal.** Delete code nobody consumes, fix three small defects and remove notes that are no longer true.

**Corrections**

- Also delete the promotion FEATURES entries and spec proofs about the outbox and Kafka: promotion.service-runtime-hardening, runtime-the-outbox-migration-equals-the-sdk-schema, runtime-creating-a-voucher-stores-one-outbox-row, runtime-creating-a-campaign-stores-one-outbox-row, and any readiness entry whose test disappears. The condition on follower notifications is met: no package plans them. Run after W4 and W7. Replace the buf.yaml entry left by W3B with its own.

**Steps**

1. Two OpenSpec changes, so either can merge alone: promotion-events-removed (promotion-service-runtime, promotion-user-erasure, the promotion contract) and small-leftovers (referral attribution, welcome panel, search listing stock) -> verify: validate --strict
2. promotion: delete the outbox writes in voucher Create and in flash sale Create and CreateIdempotent, with the event arguments they take; then the relayer, purge, events package, promotion_outbox table, settings and .env.example lines. In the snapshot only VoucherChanged and FlashSaleChanged use this outbox; check again before deleting -> verify: promotion suite green, zero-hit grep
3. Remove the topic from infra/compose/topics.txt, the GitOps topic job (snapshot platform-gitops/platform/infra/redpanda.yaml) and AGENTS.md; remove VoucherChanged and FlashSaleChanged from the contract and from monetization_compat_test.go -> verify: topic comparison test green, contract tests
4. Update what pins the old text: promotion README and its tests (internal/docs/readme_test.go, internal/config), promotion FEATURES.yaml, the matching bullets in the notification README and the CONTEXT_MAP row. Leave the PROMOTION preference default: no screen shows it -> verify: docs-sync, features check
5. referral ApplyUserRegistered: registered_at = LEAST(stored, new) -> verify: red store test, a second UserRegistered with another event id and a later time does not make the account younger
6. buyer WelcomePanel: read the account age first and return before the other four calls when the account is too old or the age is unknown -> verify: red vitest, 1 call for an old account
7. search GetListingStock: RequireService before validation -> verify: red rpc test, an anonymous call with no ids gets UNAUTHENTICATED
8. listing FEATURES.yaml: point listing.stock-reservation at inventory/oic_inv_inventory_reservations.feature; cite the SDK outbox tests as the proof for listing.event-durability; remove the README bullet -> verify: features check --strict
9. Delete the stale contradiction notes in the order and payment READMEs (snapshot team-order/README.md:290, team-payment/README.md:374-379) after confirming that seller-settlement-credit, seller-refund-deduction and order-lifecycle-guards now say the payment is refused -> verify: grep of openspec/specs, and TestReadmeDocumentsUnpaidCancel_task5, which reads that README, stays green
10. contracts: state 'integer VND' on the Cart, CartItem, CheckoutGroupQuote and PreviewCheckoutResponse amounts; close G3 and G5 in docs/frontend/gaps.md, since G5 is already served by ErrorInfo reasons -> verify: buf lint

**Proof.** Four red tests (referral, welcome panel, listing stock, and a promotion test that creating a voucher works without the outbox table) turn green. End to end: the existing promotion, referral, inventory and welcome e2e features stay green after the topic is gone.

**Depends on.** Track D merged; W4 (promotion voucher package and order.proto), W7 (search), T1 (topics.txt and redpanda.yaml), W3 change B (buf.yaml entry)

**Touches.** contexts/growth/{promotion,referral}, contexts/catalog/{listing,search}, apps/buyer/src/features/welcome, contracts/platform/{promotion,order}/v1, infra/compose/topics.txt, infra/gitops, AGENTS.md, docs/{architecture,frontend}, READMEs of order, payment, notification, promotion, listing, openspec/

**Risks.** Removing two messages needs a recorded buf breaking exception.

**Decisions**

- Stop producing rather than emit every change: there is no consumer, and today's events are incomplete because updates and deactivations send nothing.
- P1-39: the other two cases are accepted and written in the referral README. Redeem without a referee lock is protected by the unique referee_id. A reward missed because the order event came first needs an outage longer than the time from sign-up to completed order.
- P1-40: the stored-verdict note is accepted; referral sends a verdict only for a code. A slightly negative age still shows the panel, which is right for clock differences.
- X-33: the marketplace is VND only; no currency field.
- No broker-down e2e scenario for listing durability: the shared outbox tests prove it and the scenario is slow on this machine.

## M8. Refund claims on cash-on-delivery returns are checked, and abuse reaches an admin

Wave 6 (merge after M7), size M, approved. Covers the owner decision of 2026-12-23 on P1-04.

**Goal.** A seller who closes a COD return as refunded outside the system can be contradicted by the buyer. A seller with an unusual share of such refunds is put in an admin queue. Only an admin applies a penalty.

**Steps**

1. OpenSpec change cod-refund-abuse: deltas on order-dispute-refund, return-refund-settlement, dispute-escalation, dispute-cases-ui, notification-order-work, order-user-obligations, order-user-erasure, edge-route-policy and audit-query-contract, plus a new admin queue requirement -> verify: openspec validate --strict
2. New column order_returns.status_changed_at, stamped by TransitionReturn and ReapproveReturn and filled from updated_at for old rows. It replaces a separate settled_at, because SETTLED_OUTSIDE is terminal. CanEscalate (snapshot team-order/internal/order/return.go:127) is true for: a REJECTED return as today, or within 7 days of status_changed_at even when the return window is closed; a SETTLED_OUTSIDE return within 7 days of status_changed_at; an APPROVED return on an order without paid_at, from 3 days after status_changed_at and with no end. Update the can_escalate comment in order.proto -> verify: table test for SETTLED_OUTSIDE at day 6 and day 8, APPROVED COD at day 2 and day 4, APPROVED online at day 4 (false), REJECTED on day 6 after the window closed (true), and REFUNDED (false)
3. order rpc wireReturn (snapshot team-order/internal/rpc/return.go:155-164): remove the early return for statuses other than REJECTED, so GetReturnRequest and ListOrderReturns give the same can_escalate. apps/buyer return view (snapshot ReturnRequestSection.tsx): when canEscalate is true, the button reads 'Chưa nhận được tiền' for a SETTLED_OUTSIDE or APPROVED return and 'Khiếu nại lên Agora' for a REJECTED one. EscalateDisputeModal gets a matching description, because today it says the buyer disagrees with the seller's decision. CreateDispute itself does not change -> verify: red rpc test, GetReturnRequest and ListOrderReturns both answer can_escalate true for a fresh SETTLED_OUTSIDE return; engagement test that CreateDispute accepts it; vitest for the three statuses
4. contracts order.proto: event ReturnSettledOutside(return_id, order_id, buyer_id, seller_id, refund_amount, settled_at), written to the order outbox in the transaction of APPROVED -> SETTLED_OUTSIDE. It is not ReturnRefunded, so payment and analytics do nothing. contexts/messaging/notification events/order.go tells the buyer: 'Người bán báo đã hoàn tiền cho đơn <id> ngoài hệ thống. Nếu chưa nhận được tiền, hãy báo trong 7 ngày', with a link to the order -> verify: store test that a won transition writes one row and a lost one writes none; notification handler test; payment and analytics ignore the type
5. A buyer-favour ruling on a SETTLED_OUTSIDE return moves no money and does not change the return: DisputeHandler acknowledges it (M1). RULING_TEXT stays as it is. apps/buyer ReturnRequestSection passes the returns to OrderDisputeList, which adds 'Agora không giữ tiền của đơn COD nên không thể hoàn thay người bán' when the ruling is BUYER_FAVOUR and the linked return is APPROVED or SETTLED_OUTSIDE on an order never paid online. The apps/admin confirm text becomes: 'Xác nhận phán quyết người mua thắng? Yêu cầu trả hàng đang chờ hoặc bị từ chối sẽ được duyệt. Đơn đã thanh toán trực tuyến sẽ được hoàn tiền; với đơn COD, hệ thống không hoàn tiền.' -> verify: dispute handler test, vitest for the buyer list (COD and online) and for the admin dialog
6. New order migration: seller_cod_flags (id, seller_id, settled_count, delivered_count, window_start, status, created_at, resolved_at, resolved_by, outcome, note) with a partial unique index on seller_id WHERE the flag is OPEN, and an index on order_returns (seller_id, status_changed_at) WHERE status = 5. Before it locks the order row, the transition to SETTLED_OUTSIDE takes pg_advisory_xact_lock on the seller id. After the update it counts in the same transaction. window_start = the later of now - 30 days and the seller's last resolved_at. Settled = DISTINCT orders of the seller with a SETTLED_OUTSIDE return whose status_changed_at is after window_start. Delivered = DISTINCT orders with payment_method COD or 0 and completed_at after window_start, plus the settled orders that are not among them. At 5 settled orders or more and above 20 %, insert or refresh the OPEN row -> verify: Postgres tests at 4, at 5 of 25 (no flag), at 5 of 24 (flag), five partial returns on one order (count 1), five settled orders that are still SHIPPED (share 100 %), a seller at 3 with two concurrent settlements (one flag with count 5), and one more settlement after DISMISSED (no new flag)
7. Config: COD_REFUND_FLAG_WINDOW 720h, COD_REFUND_FLAG_MIN 5, COD_REFUND_FLAG_PERCENT 20, validated like the other lifecycle settings -> verify: config test
8. order.proto: ListSellerCodFlags(status, page), whose rows carry the counts and up to 20 of the seller's latest SETTLED_OUTSIDE returns, and ResolveSellerCodFlag(id, outcome, note) with outcome DISMISSED or ACTIONED and a required note. Add both to adminProcedures at the gateway with scope admin and update its pinned test. The order service requires both admin and order.admin, as ForceFailSaga does. Resolving is a compare-and-set from OPEN and is audited first as return.cod_flag_resolve; add that action to the catalogue comment in audit.proto and raise the pinned count by one -> verify: rpc tests for anonymous, a seller, an admin without order.admin and a flag that is already closed; the audit row; the pinned gateway policy test; the audit contract test (28 after M3, so 29)
9. apps/admin: a tab in the cases screen with the numbers, the seller's settled returns and a link to the user screen, where the existing SetUserStatus restricts, suspends or bans -> verify: vitest
10. UserObligations: for the seller, a SETTLED_OUTSIDE return counts as open for 7 days after status_changed_at; for the buyer it stays closed (M1). An open dispute or an open flag does not block deletion: the account is gone, so there is nobody left to penalise. Write this under Decisions. EraseUser deletes the seller's flags -> verify: store tests, seller 1 on day 6 and 0 on day 8, buyer 0 on both days; erasure test

**Proof.** Red first: a buyer cannot open a dispute on a SETTLED_OUTSIDE return, and five settled COD returns out of ten delivered orders create no flag. End to end: a seller settles a COD return, the buyer reports that no money came, and the admin sees the case and suspends the seller.

**Depends on.** M1 (the SETTLED_OUTSIDE status), M3 (admin menu and gateway policy), M6 (order migration order), W4 and M7 (order.proto order)

**Touches.** contracts/platform/order/v1/order.proto, contracts/platform/audit/v1/audit.proto and its test, contexts/messaging/notification, contexts/ordering/order, edge/gateway policy, apps/admin cases, apps/buyer return view, e2e

**Risks.** A shop whose goods are often returned can pass the threshold without fraud, which is why an admin decides. The share is a weak signal: a seller can lower it with his own cash-on-delivery orders, because they need no payment and he can complete them himself. The buyer's report does not depend on the share, so it stays the main signal. A ban triggers M2 and cancels the seller's unshipped orders.

**Decisions**

- Both signals count, and no penalty is automatic (owner).
- The threshold is a starting value without data behind it; it is a setting.
- The flag lives in the order service, which owns both counts. Reports are not changed: they target listings only.
- A seller who leaves an approved COD return open, or rejects it late, can also be reported. Otherwise doing nothing would be safer than recording a refund.
- The 3-day and 7-day limits were approved by the owner on 2026-12-23.
- An open dispute or flag does not block account deletion; a settled COD return blocks the seller's deletion for 7 days.

## D4. Manifest, e2e and referral page leftovers

Wave 7, size M, approved. Covers S-68, X-48, X-16, P2-GOSDK-STEP3.

**Goal.** No FEATURES entry says planned for work nobody plans, the e2e suite fakes no image it can upload, and the dead referral button is gone.

**Corrections**

- Drop the step for promotion.service-runtime-hardening, because M7 removes the entry; keep promotion.duplicate-voucher-code-conflict. Own all six buyer entries of S-29. Send size_bytes in the new e2e uploads. Move the feature counts of the listing and promotion READMEs to D6, because D5 edits the listing README in the same wave. Depends on M3, T6 and M7.

**Steps**

1. Set the three umbrella entries to automated, each with one real scenario in covered_by: bundle.create (seller/bundle_integrity.feature), listing.seller_erasure (domain/seller_erasure.feature), payment.payout-requires-kyc (payment/payout_kyc_gate.feature) -> verify: `features.py --strict` resolves each scenario
2. Set seller.route-states to not-testable with its Vitest names, and remove the note that claims an e2e for the empty product state. The two promotion entries name tests that exist: TestKafkaOutageKeepsWriteAndRelaysLater (internal/app/run_test.go) and TestDuplicateVoucherCodeIsAlreadyExists (internal/rpc/errors_test.go) -> verify: features.py checks that file and name exist; no new Go test is needed
3. Five buyer entries (orders.detail-anatomy, account.following-tabs, account.favorites-url-state, listing.pdp-anatomy, listing.pdp-ai-recs-hidden) and account.referral: map each acceptance line to an existing Vitest (the page tests of following, favorites, listing and orders exist) and set not-testable. Write a Vitest only for a line with no proof, and correct the stale note that recommendations.feature cannot be collected. This also settles S-29 -> verify: no `status: planned` in any manifest
4. Update tools/asdlc/floor.yaml with `units.py --update-floor` -> verify: automated rises by 3 and automated_or_planned falls from 776 by the entries that became not-testable; the PR body states both numbers
5. Referral page, OpenSpec change drop-generate-referral-code. GetMyReferral creates the code on first read, so remove the whole path: GenerateReferralCodeButton, ensureReferralCodeAction, createReferralCode in lib/gateway/referral.ts, their tests, the entry account.generating-a-code, and the generate lines of account.referral (api, ui, acceptance). The delta changes the requirement sentence 'Generate-code and redeem SHALL be Server Actions' as well as the scenario. The branch for an empty code keeps its text and the disabled invite button -> verify: red Vitest first: an empty code renders no 'Tạo mã giới thiệu' button
6. e2e images: d1_pdp_steps.py (images branch) and d1_discovery_steps.py (_install_image_route) upload the PNG through GetImageUploadUrl, as storefront_customisation_steps.py does, and use the returned keys. Keep a route only for the slow image, which waits and then calls route.continue_ -> verify: the discovery and PDP e2e groups are green on a feature env
7. Delete e2e/scripts/upload_test_results.py and its three README places; drop the CI and stub bullets there, and the hand-written feature counts in the listing and promotion READMEs -> verify: grep DD_API_KEY and upload_test_results is empty

**Proof.** Red: the new Vitest for the referral page, and a grep for `status: planned` with 12 hits. Green: features-check strict, the buyer suite, the promotion README tests, and the PDP, discovery and referral e2e groups.

**Depends on.** Track D merged

**Touches.** contexts/{catalog/listing,payment/payment,growth/promotion}/FEATURES.yaml, contexts/{catalog/listing,growth/promotion}/README.md, apps/{buyer,seller}/FEATURES.yaml, apps/buyer/src/app/(shop)/account/referral/, apps/buyer/src/features/account/referral/, apps/buyer/src/lib/gateway/referral*, openspec/specs/ui-account, tools/asdlc/floor.yaml, e2e/tests/e2e/step_definitions/d1_*, e2e/scripts/, e2e/README.md

**Risks.** Marking an entry not-testable without a real proof hides a gap: features.py checks that the named test exists, not what it proves, so the reviewer reads it. The web cluster may also plan S-29: do it here only.

**Decisions**

- tei-fake and llm-fake are accepted as stand-ins for an external model provider; standing.yaml already makes them the default. They are not mocks of our own services
- The RPC CreateReferralCode stays: e2e flows and the referral tests use it
- Fixed sleeps (wait_for_timeout in 30 files) are replaced when a step file is next edited: one BACKLOG line, no sweep
- No new e2e scenario: the slim suite rule proves screen states with Vitest

## D5. Delete events that have only one side

Wave 7, size M, approved. Covers S-11, X-28.

**Goal.** The five event types without a producer or without a consumer are gone from the contract, the code and the specs.

**Corrections**

- 2026-12-24: fix/leftovers-all makes the analytics engagement consumer skip event types it has no fact for. Reread it before step work.
- Replace the BACKLOG line about removing the buf.yaml entry: D6 removes the last entry in the next wave. After W7, check again that nothing outside the three handlers uses PartialUpdate. Leave the promotion events to M7.

**Steps**

1. Change 1, drop-unproduced-listing-events. Deltas: search-read-model-deletes (both requirements that name the events, and the scenario 'A newer status event'), search-retrieval (scenario 'Fine-grained price or status update'), engagement-sdk-runtime (scenarios at 419 and 429) -> verify: openspec validate --strict and spec_lint
2. Red tests in search and engagement that send the event by its raw type string: a ListingStatusChanged with REJECTED leaves the document and the feed row in place, because the type is unknown and is acknowledged -> verify: red today, since both handlers delete
3. Search: remove baseInfoChanged, pricingChanged, statusChanged, classifyFields and their cases in internal/events/listing.go, and PartialUpdate from the Index interface, document_write.go and the four test fakes; its only callers are these handlers. Tests that use it for setup (stock_integration_test.go, tombstone_integration_test.go) switch to Upsert -> verify: search suite with OPENSEARCH_TEST_URL set, otherwise the index tests are skipped
4. Engagement: remove the ListingStatusChanged case; the existing test sends REJECTED through ListingChanged -> verify: engagement suite
5. Remove what still names them: two search FEATURES entries (newer status event, fine-grained price), the READMEs of search, engagement and listing, the comment in the notification FEATURES.yaml, e2e/tests/e2e/flows/srm_events_flow.py with its decoder branches, e2e/unit/test_srm_envelopes.py, and the docstring in srm_support.py -> verify: grep finds the three names only in the archive; e2e unit tests are green; floor counts updated
6. Contract: delete the three messages from contracts/platform/listing/v1/listing.proto. `buf breaking` uses the FILE rules and refuses it, so add `breaking.ignore_only: MESSAGE_NO_DELETE` for that one file in contracts/buf.yaml -> verify: the proto job is red without the entry and green with it; all Go units build and the web apps type-check
7. Change 2, drop-unconsumed-events, as its own PR. Remove UserRoleGranted (identity become_seller.go, events/publisher.go, README; specs identity-seller-onboarding and identity-handoff-contract) and ReferralRewardReleased (referral events.go, sweeper, README; specs referral-service, q7-referral-welcome-contract, new-user-vouchers). Contract tests that name them: gaps_contract_docs_test.go, identity gaps_contract_test.go, q7_contract_compat_test.go. The promotion test that uses the type as an 'other event' takes a different type. Replace the listing entry in buf.yaml with entries for identity.proto and referral.proto -> verify: identity, referral and promotion suites and the proto job
8. In change 2 move the exactly-once proof from the outbox row to the state: one stored role plus one auth.become_seller audit entry; reward RELEASED and released_xu raised once. Change the three steps in seller_onboarding.feature and the step in referral_reward.feature the same way -> verify: the concurrency tests go red when the lock is removed by hand; both e2e groups are green
9. Update 'One side is missing' in docs/architecture/CONTEXT_MAP.md in each change; add one BACKLOG line to remove the buf.yaml entry at the next contract change -> verify: repo_doctor and `units.py --check`

**Proof.** Red: the raw-type tests in search and engagement. Green after each change: the suites named above, the search delete e2e group after change 1, and the seller onboarding and referral reward groups after change 2.

**Depends on.** Track D merged; D3 preferred first, so that the proof check catches stale names; not required

**Touches.** contracts/platform/{listing,identity,referral}/v1/, contracts/buf.yaml, contracts/*_test.go, contexts/catalog/{search,listing}, contexts/community/engagement, contexts/messaging/notification/FEATURES.yaml, contexts/identity/identity, contexts/growth/{referral,promotion}, e2e/tests/e2e/, e2e/unit/test_srm_envelopes.py, openspec/specs/, docs/architecture/CONTEXT_MAP.md, tools/asdlc/floor.yaml

**Risks.** Change 2 touches concurrency tests that count outbox rows; the new assertion must still fail when a reward is released twice. The ignore entry also hides another deleted message in the same file until it is removed.

**Decisions**

- promotion.events and its two events are not touched here: M7 removes them in wave 6
- No reserved names and no dual reading: there is no stored data to protect
- No new gate that lists producers and consumers: CONTEXT_MAP.md holds that list
- The call cycle between contexts stays as ADR-0020 says; the declared-call check stops it from growing
- Two changes in two PRs; each can merge alone, and both are approved

## D6. Small wrong settings, names and README lines

Wave 8, size M, approved. Covers S-04, S-16, S-55, S-57, S-60, S-61, S-62, P1-38, P2-DAI-PG.

**Goal.** Settings that no code reads are gone, compose starts correctly on a cold machine, and per-unit READMEs carry no stale gap.

**Corrections**

- Take over the README lines of T8 (audit duplicate rows, order scopes, gateway per-replica limits and the ADR-0010 TODO), the feature counts from D4, and the ACL comment step of D7, since D6 already edits redpanda.yaml. Remove the last buf.yaml ignore entry. Run after W7, D5 and W8.

**Steps**

1. Red test in tools/asdlc/tests/test_compose_lint.py: every healthcheck with pg_isready in infra/compose/infra.yaml names `-h 127.0.0.1`. Then change the three (postgres, postgres-mlflow, postgres-langfuse: the same image, whose init phase answers on the socket only). Track D did not do it: the old form is still on td/mvinfra -> verify: red, then green; on a new feature env with empty volumes no migrate job fails
2. Set MODEL_SERVER_URL=http://modelserve-router:8100 and the router dependency on search and search-indexer in infra/compose/services.yaml, remove both from e2e/compose/standing.yaml, and correct CONTEXT_MAP.md:65, e2e/compose/README.md:116 and the search README -> verify: `docker compose config` with standing.yaml is unchanged for both services; a listing created on the plain stack has an embedding
3. Delete IDENTITY_EVENTS_TOPIC from verification and ai in compose, and ERASURE_CONSUMER_GROUP from ai (the code reads KAFKA_IDENTITY_TOPIC, ERASURE_TOPIC and ERASURE_GROUP), with their three entries in infra/gitops/tests/local-only-keys.yaml. contexts/ai/recsys/tests/test_erasure_compose.py::test_aue33_ai_consumer_env expects the group in compose: let it read the code default, as its analytics test does -> verify: removing only the exception entries first makes test_config_agreement.py fail; then that test and the recsys test are green
4. Delete EMBEDDING_DIM: config.go:31 and the key list in config_test.go of search, .env.example, the README rows, and the mention in contexts/ai/modelserve/README.md:140. One constant in internal/index serves mapping.go and embed_client.go -> verify: search suite and `make check-env UNIT=contexts/catalog/search`
5. Referral dead-letter topics: referral.order.dlq becomes order.events.referral.dlq; referral.identity.dlq becomes identity.events.referral-signup.dlq, because identity.events.referral.dlq is already the erasure DLQ. Edit config.go, .env.example, README, topics.txt, the job in infra/gitops/platform/infra/redpanda.yaml, e2e referral_erasure_pending_steps.py:14, and the five Go test files that hold the old names (app_test, erasure_test, workers_test, deliverables_test, referral_settings_test) -> verify: change the expected names in referral_settings_test.go first and see it red; then the referral suite, the topic agreement test and the referral erasure e2e group
6. README lines: analytics (delete the bullets on the interceptor comment, AGENTS.md and stale paths; fix the five paths; correct the forecast status line), AGENTS.md engagement row (add wishlist, follows, collections, loyalty, reports) and its bullet, audit (offset paging can repeat rows; the metadata trust limit links to ADR-0010), search (drop the DLQ bullet: the GitOps job creates those topics now) -> verify: README tests of these units; each remaining bullet was checked against the code
7. Remove the per-unit 'no CI' sentences that Track D leaves (analytics, chat, engagement, gateway, notification, verification, listing, promotion, featurestore, e2e): docs/agents/project.md states the rule once -> verify: a case-insensitive grep for `CI workflow`, `CI config` and `.github` over the unit READMEs finds none

**Proof.** Red first: the healthcheck lint, the config agreement test and the renamed DLQ expectation. End to end: a throwaway feature env with empty volumes starts at the first `agora_env.py up`, then smoke e2e plus one search by meaning.

**Depends on.** Track D merged

**Touches.** infra/compose/{infra,services}.yaml, infra/compose/topics.txt, tools/asdlc/tests/test_compose_lint.py, e2e/compose/, e2e/tests/e2e/step_definitions/referral_erasure_pending_steps.py, infra/gitops/tests/local-only-keys.yaml, infra/gitops/platform/infra/redpanda.yaml, contexts/catalog/search, contexts/growth/referral, contexts/ai/recsys/tests/test_erasure_compose.py, contexts/ai/modelserve/README.md, docs/architecture/CONTEXT_MAP.md, unit READMEs, AGENTS.md

**Risks.** Compose edits reach every feature env. The guard hook may block .env.example files; then the owner makes those two edits. Many units pin README text in tests, so run each touched unit suite.

**Decisions**

- The audit cursor change is parked: newest-first offset paging repeats rows and does not lose them, and the main spec fixes the offset form
- The local gate is the rule for checks; Track D writes that text and this package only removes leftovers
- No migration of old topics: they are recreated with the stack
- Vectors on the plain local stack come from tei-fake, so this step gives parity with e2e, not real semantic quality

## D7. GitOps leftovers and one first-deploy checklist

Wave 8, size M, approved. Covers P1-16, P1-18, X-20, X-52.

**Goal.** The GitOps folder has no unreferenced file and no runbook without a case, and all steps that wait for a real cluster are in one list.

**Corrections**

- Move the ACL comment step to D6. Run last. Add to the first-deploy checklist: the Vault seed job overwrites hand-set GA4 keys (P1-20), and TRUSTED_PROXIES for the seller and admin apps (S-24, where the one-line fix is probably not enough).

**Steps**

1. docs/asdlc/release.md, new section 'First deploy checklist': import the GTM container, no CDN cache for signed-in /listing pages, build arguments per environment, real GA4 keys in Vault, one listing-replay run with its consumer stopped, retention of identity.events and referral.events, SASL and ACLs on, NetworkPolicy on, KYC bucket and key, image tags for the seller and admin apps, eval deployed or its gateway address removed -> verify: each line names its file or command; old deploy-order notes are not copied
2. Extend the intended ACL comment in infra/gitops/platform/infra/redpanda.yaml with identity, referral, engagement and listing events: the only producer from CONTEXT_MAP.md, and the consumer groups from the config defaults of the units, because the map does not list groups -> verify: test_ga4_relay_manifests.py, which reads this comment, still passes
3. Ingress: make controller_http_snippet() in test_handoff_log_redaction_manifests.py read data.http-snippet of configmap.yaml, the file that is applied; then delete platform/ingress-nginx/values.yaml, whose log_format is the same -> verify: the test is red after breaking the format in configmap.yaml and green with it restored
4. OpenSpec change drop-outbox-first-rollout: remove the requirement 'The first rollout of an outbox service never runs two relayers' from deploy-runtime. Move its scenario 'The migrate Job precedes the new pods' to the requirement on the PreSync migrate Job, and its sentence that published outbox rows are purged after 7 days to the same requirement unless another spec already states it -> verify: openspec validate --strict, spec_sync --strict
5. In the same change delete docs/runbooks/outbox-first-rollout.md, the chart value `strategy` (values.yaml:30 and deployment.yaml:13), the tests test_strategy_value_renders_recreate_deployment, test_no_committed_recreate_strategy and test_outbox_runbook_covers_autosync_and_failed_job with the docstring that names them, their three FEATURES entries, line 25 of release.md and the sentence in refresh-token-key-rollout.md:23 -> verify: `helm template` is byte-identical for every service; gitops tests green; floor count updated
6. README known gaps of infra/gitops: drop the ingress line, keep the current limits, link to the checklist -> verify: read against the files

**Proof.** Red: with the redaction test pointed at configmap.yaml, breaking its log_format fails; today that goes unnoticed. End to end: `helm template` for all services before and after is byte-identical, and the gitops tests pass.

**Depends on.** Track D merged

**Touches.** docs/asdlc/release.md, docs/runbooks/, infra/gitops/{chart,platform,tests,README.md,FEATURES.yaml}, openspec/specs/deploy-runtime, tools/asdlc/floor.yaml

**Risks.** Nothing here is proven on a cluster; the checklist says so. Raw manifests under platform/ keep their own Recreate strategy: only the chart value goes.

**Decisions**

- The spec requirement is dropped under the approved default for owner points: ADR-0022 recreates databases, so no old relayer can run beside a new one
- The two hand-kept service lists stay: tests already compare them with services/, so generating them adds a tool without a gain
- ACLs stay a comment until a broker with authentication exists
- The checklist lives in release.md; BACKLOG.md has one line that points to it

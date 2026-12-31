# Packages of typed codes

Details for [plan.md](plan.md). Paths are relative to the repository root. Rules for the builders: `.claude/skills/wave-build/RULES.md`.

**Files held by the money design until its step M4 is merged; no package edits them:** in `contexts/ordering/order/internal` `order/{return,cod_return,cancel,xu,voucher_settle}.go`,
`store/{return,cod_return,direct_refund,returns_closed,order_status,cancel,xu,user_erasure}.go`, `events/{return,payment,dispute,direct_refund,order_cancelled}.go`; all of `contexts/payment`; `packages/go/pkg/refundsplit`; `payment.proto`; the return and refund parts of
`order.proto`, except the enum and the two fields of C1. No migration in `contexts/ordering` or `contexts/payment`.

## Wave 1

### C1. The contract has an enum for every fixed set

**Goal.** Other packages and the money design find the enums they need, and a new text field for a fixed set fails a test.

**Only additions.** No field is removed or renumbered; a replaced text field gets `[deprecated = true]`. No service or app changes its behaviour here: producers and readers follow in later packages. A new field that nobody fills yet has the
comment that contract fields of this repo use, saying who fills it.

1. `order.proto`: enum `ReturnReason` { CHANGED_MIND, DEFECTIVE, WRONG_ITEM, NOT_RECEIVED, DAMAGED, OTHER }; `reason_code` on `CreateReturnRequestRequest` and `OrderReturn`. The text `reason` stays as the note of the buyer and is not deprecated.
2. `promotion.proto`: enum `FlashSaleRefusal` { NOT_ACTIVE, PRICE_CHANGED, BUYER_LIMIT, INSUFFICIENT_STOCK }; `refusal` on `ReserveFlashSaleStockResponse`; `reason` deprecated. Enum `AdPlacement` { SEARCH, HOME } with a typed field beside `placement`.
3. `identity.proto`: enum `UserStatusReason` with the seven codes of `apps/admin/src/features/admin/UsersView.tsx:17-25` plus EMPLOYMENT_ENDED and EMPLOYMENT_RESTORED; typed fields beside `AdminUser.status_reason`, `SetUserStatusRequest.reason_code` and
   `UserStatusChanged.reason_code`, which are deprecated. Enum `ConsentSource` with the values that `contexts/identity/identity/internal/rpc/privacy.go:29` accepts, beside `ConsentRecord.source`.
4. `verification.proto`: enum `KycDecision` { APPROVE, REJECT }; typed field on `ReviewKycRequest`; `decision` deprecated.
5. `analytics.proto`: enums `TrackingHealth` and `TrackingIssue` with the values that the quality report fills today; typed fields beside `status` and `reasons`, which are deprecated. When a reason carries a number, the typed form is a message with the enum and the number.
6. `notification.proto`: enum `NotificationCode` with one value for each different message that `contexts/messaging/notification/internal/events/*.go` builds today, named after the fact and the reader (for example ORDER_PLACED_SELLER, ORDER_SHIPPED_BUYER,
   ORDER_CANCELLED_PAYMENT_EXPIRED_BUYER). Message `NotificationParams` with typed optional fields and never a sentence: order id, listing id and title, sender name, tracking code, amount, previous amount, xu, currency, stock, deadline (timestamp), moderation reason (enum).
   `Notification` gets `code` and `params`; `title` and `body` stay without deprecation until C5. The money design adds its stages to this enum in M5, so leave the numbers from 100 on free and say so in a comment.
7. `listing.proto`: `ListingStatus status_filter` on `ListListingsRequest`, read by `listing`; `status` deprecated and not read any more.
8. Test, new file `contracts/fixed_sets_contract_test.go`: walk every field of every message of `platform.*`. A live `string` or `repeated string` field whose name is or ends in `status`, `state`, `type`, `kind`, `reason`, `reasons`, `reason_code`, `role`, `roles`,
   `decision`, `source`, `placement`, `step`, `surface`, `action` or `carrier` fails, unless an allow list in the test names it with a reason of one line. An entry of the list whose field is gone, deprecated or typed fails too. Fields of `payment.proto` and
   the order fields that later packages type are entries that name the package that removes them.
9. `typed_sets_contract_test.go`: rows for every new pair, and for `ReferralReward.reason` and `SummarizeReviewsResponse.sentiment`, which are missing.
10. Spec: OpenSpec change `typed-code-contract` with a delta on `typed-app-values`: the general rule "a fixed set travels as an enum; its words are looked up by the reader" with the two tests as proof. Entries in `contracts/FEATURES.yaml`.

**Proof.** The guard of point 8 is red on today's contract first. `buf lint` and `buf breaking` are green, `make proto` and `contracts/consumer_codegen_test.sh` build every consumer.
**Touches.** `contracts/**`, `openspec/changes/typed-code-contract`. Consumers only when their build breaks.

### C2. What reads wrong today

1. **Suggested replies** (`contexts/ai/ai/app/modules/business/ai_assistant/copilot.py`, `copilot_llm.py`). A `CopilotIntent` StrEnum, one function that returns it, and whole phrases through `app.core.text.has_phrase` in place of substrings. Red first: "Sản phẩm này có tính năng gì?" must not
   get the reply on size, "Bên mình có sản phẩm nào khác?" not the one on stock, "giá size L" not the one on wholesale price. The other questions that the tests hold keep their intent. `claims_availability` has the same trap.
2. **Voucher state.** One function `voucherState` and one label table in `packages/web/contract/src/views/vouchers.ts`, with the five states of admin (`apps/admin/src/features/vouchers/domain/voucherFormat.ts:35`): used by admin and seller; both copies go. Red first: a seller voucher with no use left reads "Đã hết lượt"
   as in admin. Keep the texts of admin where the two apps differ.
3. **Order status words.** COMPLETED reads the same in all three apps: "Đã hoàn thành". One table `ORDER_STATUS_TEXT: Record<OrderStatus, string>` in `packages/web/contract/src/views/orders.ts`, exported; the copies in the apps go. Tabs keep a shorter text only when it is the same word for every app.
   Do not edit the return and refund parts of that file.
4. **Raw codes that staff read.** Label tables for the account status reason (`UsersView.tsx`, `CustomerView.tsx`), the health of services (`CockpitView.tsx`) and tracking quality (`TrackingQualityPanel.tsx`), each a `Record` over a union or enum with "Không xác định" for an unknown code. They read the
   strings of today; C6 moves them to the enums of C1. The provider error of `RefundsView.tsx` belongs to the money design.
5. **Share preview** (`contexts/growth/referral/internal/sharelink/sharelink.go:182-190`). The real brand and its image host go: the stored title and description are empty and `image` too, and the buyer page writes the preview from kind and id. No app renders them today; check it. If a reader needs a text, use the app name of
   `packages/web`, never a literal in Go.

**Proof.** Each item starts red. **Touches.** The files named, their tests, specs `ai-copilot-grounding`, `promotion-seller-self-service` or the spec that owns the behaviour, `FEATURES.yaml` of the units, e2e page objects that name a changed text.

### C4a. The status of a listing is a type

**Goal.** No code of `contexts/catalog` compares or writes the status of a listing as a typed word.

1. `contexts/catalog/listing/internal/store`: `type ListingStatus string` with six constants equal to `enumtext.Of` of `listingv1.ListingStatus`, one test that walks the proto enum. The struct field, function parameters and the state machine use the type, so the compiler finds every place.
2. SQL text in Go takes the value as a query parameter, or is built from the constant where a partial index needs a literal. Check the plan of those queries with `EXPLAIN` in a store test when an index is involved.
3. `search`: the triple copy of "published" (`internal/index/filters.go:15`, `internal/rpc/visibility.go:18`) becomes one constant, and the mapping in `internal/events/listing.go:225` becomes `enumtext.Of`, so held, banned and pending_review keep their name.
4. The hand-written maps between text and enum (`listing_wire.go:56,117`, `events/identity.go:126`) become `enumtext`.
5. Guard, used by later packages too: a Go test helper in `packages/go/pkg/sqlguard` that parses the string literals of a directory and reports `status|state|kind|type|source|scope|reason|method` compared with a number or a quoted word, with an allow list by file and text. A test in `listing/internal/store` and one in
   `search` call it. Migrations are not read.

**Proof.** No behaviour changes: every existing test stays as it is. The guard is red before step 2. `make check UNIT=contexts/catalog/listing` and `UNIT=contexts/catalog/search` run with stores and skip nothing.
**Touches.** `contexts/catalog/**`, `packages/go/pkg/sqlguard/**`. No proto, no migration.

## Wave 2

Starts from the integration branch of wave 1.

### C4b. Growth and identity: constants, typed answers, reasons

1. `sqlguard` runs over `referral`, `promotion`, `identity` and `verification` and is red first. Values in SQL text come from constants as parameters; where a partial index or an `ON CONFLICT` predicate needs a literal, the text is built from the constant and a store test with `EXPLAIN` shows that the index is used, as C4a did.
   Shared predicates are built once: identity has `status <> 'deleted'` in more than ten places, promotion writes the flash sale `CASE` twice.
2. The numbers that promotion copies by hand from the proto (`voucher.go`, `consumer/issue.go`, `store/{voucher,subscription,sponsored}.go`) are declared once from the generated value.
3. `promotion` fills `ReserveFlashSaleStockResponse.refusal` and `ListSponsoredSlotsRequest.ad_placement` is read; the old text stays filled until its readers are gone. `order/internal/order/flashprice.go`, which is not held, decides by `refusal` and loses its copy of the word.
4. `identity`: `SetUserStatus` takes `reason`; an unspecified or unknown value is refused with `INVALID_ARGUMENT`; the store keeps the `enumtext` form; `AdminUser.status_change_reason` and `UserStatusChanged.reason` are filled; the two employment reasons are refused from a caller. The admin app sends and reads the enum, and its label table
   becomes `Record<UserStatusReason, string>`. `ConsentRecord.consent_source` is filled.
5. `verification`: `ReviewKyc` reads `review_decision`; `NormalizeDecision` and its aliases go; the admin app sends the enum. An unknown stored KYC status is an error and never PENDING.
6. Refusal reasons for the four referral refusals (SELF_REFERRAL, ALREADY_REDEEMED, NOT_ELIGIBLE, REFERRER_CAPPED) and ACCOUNT_LOCKED, with English messages; the buyer app has the Vietnamese text for each. `contracts/testdata/refusal-reasons.json` and its test cover promotion, verification and referral, and the skip of `.platform` domains goes,
   except for the reasons of `payment`.
7. Comparisons with an error message (`identity/internal/rpc/privacy.go:129`, `auth.go:157`, and the one in promotion) use a sentinel error.

**Proof.** `make check` with stores for the four units; no assertion on stored text changes. **Touches.** `contexts/growth/**`, `contexts/identity/**`, `order/flashprice.go`, `contracts/testdata`, the admin screens of users and KYC, the buyer referral form, `BACKLOG.md` never.

### C7. Eval and the rule-based texts of the assistant

1. `contexts/ai/eval`: one package with typed `Verdict`, `ItemKind`, `LabelSource`, `LabelMode`, `WorkStatus`; the raw words in Go and SQL go; `sqlguard` runs over the store, red first. No stored text changes.
2. `contexts/ai/ai`: `StrEnum` for guard mode and verdict, arm status and principal type; the values stay.
3. The features of the assistant and the criteria of the judge are one list each in `contracts/testdata`, compared by a test in every part that has a copy (ai, its two scripts, eval, langfuse-setup, admin).
4. The words of rule-based answers in `ai_assistant/{copilot,shopping,guard,reviews}.py` move into one module per language, `texts/vi.py`, keyed by a StrEnum, with a test that every key has a text. The logic files hold no sentence. No request carries a language yet; the function takes it with `vi` as default. The answers stay word for word.

**Proof.** The full suite of ai with no changed assertion; `make check UNIT=contexts/ai/eval` with stores. **Touches.** `contexts/ai/{ai,eval,langfuse-setup}`, `contracts/testdata`, the eval screens of admin only for the shared list.

## Wave 3

Starts from `feat/logistics-service`, which holds waves 1 and 2 and the logistics service. The app L4 of `plans/logistics/packages.md` is built at the same time.

### Who owns the shared files of this wave

| File | Owner | The others |
|---|---|---|
| `contracts/**`, `packages/go/**`, `edge/gateway/**` without `.env.example` | C4c | report a wanted line |
| `packages/web/contract/src/**` without `views/parcels*`, `apps/{admin,buyer,seller}/**`, `packages/web/AGENTS.md`, ADR FE-0010, existing page objects and steps in `e2e` | C6 | report a wanted line |
| `apps/shipping/**`, `views/parcels*`, `packages/web/{session,scripts}/**`, `units.yaml`, `asdlc.config.yaml`, `infra/**`, `.gitea/**`, `tools/**`, `.claude/**`, `docs/**` without FE-0010, root files, `openspec/config.yaml`, `e2e/config`, `e2e/unit`, `e2e/tests/e2e/flows/auth_flow.py`, the READMEs of `e2e` | L4 | report a wanted line |
| `openspec/changes/<id>/` | the package of the change | nobody edits `openspec/specs` |

### C4c. Analytics, gateway, engagement, chat: typed codes

Starts from the integration branch of wave 2. Built beside C6 (label tables of the web apps) and L4 (`apps/shipping`).

**Goal.** No Go code of `analytics`, `gateway`, `engagement` and `chat` compares, writes or sends a status, kind, type or reason as a typed word. The tracking report answers with enums. The leftovers of wave 2 in `eval` are closed.

**Text does not change.** Rows in DuckDB and Postgres, Kafka payloads, log and metric values and the JSON of `GET /api/admin/metrics` keep every byte; new proto fields come beside them. No migration, no edit of `payment.proto`. Existing assertions stay; a test may only get a type conversion, or typed input beside its text input.

Paths below: `A` = `contexts/analytics/analytics/internal`, `G` = `edge/gateway/internal`, `E` = `contexts/community/engagement/internal`, `H` = `contexts/messaging/chat/internal`, `V` = `contexts/ai/eval/internal`.

1. **Contract** (`contracts/platform/analytics/v1/analytics.proto`), additions only. It removes the three entries that name C4c in `contracts/fixed_sets_contract_test.go`.
   - `TrackingTypeQuality`: `EventType tracked_type = 6`; `event_type` deprecated.
   - Enum `AiSurface` { ASSISTANT, CHAT_COPILOT, MAGIC_LISTING, REVIEW_SUMMARY }; `AiSurfaceRow.ai_surface = 7`; `surface` deprecated. Enum `AiAction` { SHOWN, ACCEPTED, EDITED, DISMISSED } for the property `action` of the beacon, which stays in the text map.
   - `TrackingEvent`: `platform.payment.v1.PaymentMethod payment_method = 27`; `payment_type` deprecated. `shipping_tier` has the same defect, but the name guard does not see it: `ShippingTier delivery_tier = 28`; `shipping_tier` deprecated.
   - The comment "Not set yet: analytics sets both." at `health` and `issues` goes. Four new rows in `typed_sets_contract_test.go`.

2. **`sqlguard`** (`packages/go/pkg/sqlguard`), red first on its own table test. It also reads columns named `verdict` and `mode` (whole word or after `_`, so that `model_version` and `moderation_*` do not match), the reversed form `'word' = ANY(tags)`, and `json_extract_string(x, '$.action') = 'word'` with `IN`. A static search with the two new column names finds nothing in catalog, growth, identity and eval; the reversed form finds the six places of point 8.
   New tests `A/warehouse/sqlguard_test.go`, `E/store/sqlguard_test.go` and `H/store/sqlguard_test.go` call `sqlguard.Check(t, "..")`. Expected: analytics and engagement red, chat green from the start. The gateway has no SQL and gets no guard.

3. **Analytics: the types.** New file `A/warehouse/codes.go`: `EventType`, `PrincipalType`, `OrderFactStatus`, `EngagementFact`, each a `string` type with constants, and tests that walk `analyticsv1.EventType` and `commonv1.PrincipalType` as C4a does for `ListingStatus`. `enumtext.Of` gives "" for the unspecified value, but the warehouse stores `unspecified`: keep that word as a constant. The record fields and `TypeQuality.EventType` take the types. Convert to `string` where a value is bound to DuckDB.

   | Place | Raw today | Becomes |
   |---|---|---|
   | `A/events/tracking.go:82-131`, `:134-145` | 22 event names, 3 principal types, `unspecified` twice | `enumtext.Of` with the unspecified constant as fallback |
   | `A/events/order.go:67,91,148` | `PAID`, `CANCELLED`, `REFUNDED` | `OrderFactStatus`. `OrderStatus` has no REFUNDED, so this set belongs to the warehouse |
   | `A/warehouse/warehouse.go:244-252` | seven untyped fact names | `EngagementFact` |
   | `A/warehouse/ga4_names.go:3-15` | four event names as keys | keys are `EventType`; the GA4 names stay, held by `contracts/testdata/ga4-event-names.json` |
   | `A/warehouse/duckdb/tracking_events.go:66,91` | `"user"` | `PrincipalUser` |
   | `A/query/ga4_reconcile.go:30`, `A/query/duckdb.go:196` | lists of event names | lists of constants |
   | `A/query/querytest/memory.go:88-96` | five event names (not a `_test.go` file) | constants |
   | `A/ga4relay/ledger.go:14-15` and the DDL at `:39,:44` | `claimed`, `sent`, `DEFAULT 'sent'` | type `ledgerState`; the DDL is built from the constant |
   | `A/ga4relay/client.go:40,111,121`, `relay.go:77-92,167,184,192,199,218,226,243`, `mapping.go:45-55,78` | `4xx`, `exhausted`, `store`, `invalid`, `no_client_id`, `claimed`, `no_consent` | types `FailReason` and `SkipReason`, same words |
   | `A/ga4relay/relay.go:293` | `purchase` | `warehouse.GA4EventName(EventPurchase)` |

4. **Analytics: SQL text.** The queries are already built with `Sprintf` and use `?` by position. Put the constants in through indexed verbs (`'%[3]s'`) and leave the arguments alone. Views cannot take parameters.
   - `A/query/duckdb.go:34-40,302,321,333,408-412,414`: event types.
   - `A/query/reports.go:27,105,157,199`: `sign_up`, `experiment_exposure`, `ai_interaction`; `:194-197,200`: the four actions from `AiAction`; `:168`: `unassigned`, one constant.
   - `A/warehouse/duckdb/schema.go:226,234` and `erase.go:119,120,125`: `principal_type` with `'user'`.
   - `A/warehouse/duckdb/facts.go:152`: `LISTING_STATUS_DELETED` twice, from `ListingStatus_LISTING_STATUS_DELETED.String()`, as `A/events/listing.go:45` writes it.
   - The prefix `anon:` (`schema.go:236`, `duckdb.go:337`, `reports.go:27,105`) becomes one constant of `warehouse`.
   - A test compares the SQL text of each view before and after.

5. **Analytics: the report.**
   - `A/rpc/tracking_quality.go:87-105`, `ga4_reconcile.go:23-61` and the constants in `handler.go:138-139`: the code decides with `TrackingIssue` and `TrackingHealth` and fills `health` and `issues`. `status` and `reasons` are derived from them and stay filled (`OK`, `DEGRADED`; `stale`, `lagging`, `incomplete`, `ga4_missing`, `ga4_divergence`). `issues` has the alphabetical order of `reasons`. `ga4_missing` alone leaves the health at OK.
   - `tracking_quality.go:78-84` fills `tracked_type`. `A/rpc/reports.go:170-172` fills `ai_surface`; a stored surface outside the enum is `AI_SURFACE_UNSPECIFIED` with its text kept.
   - `A/events/tracking.go:69-70` reads `payment_method` and `delivery_tier` and stores the words of today (`COD`, `STANDARD`).

6. **Gateway.**
   - `resolvedPrincipal.ptype` (`G/edge/forward.go:43`) becomes `auth.PrincipalType`; the word `"anonymous"` as an id becomes the constant `anonymousID`. One method `p.anonymous()` for the type and one for the check that also refuses an empty id. **The checks are not all equal:** some also compare the id with `anonymous`, others do not. Keep each condition as it is.
     Places: `promotion.go:32`, `principal_log.go:11-17`, `realtime.go:132,137`, `cart.go:124`, `verification.go:141`, `cockpit.go:157,175`, `auth.go:78,97,149,152,172,192,212,232`, `policy.go:104,107`, `order.go:339`, `interceptors.go:220,232,274`, `promotion_voucher.go:78`, `http.go:105-107`, `forward.go:185,196,232,289`, `payment.go:225`, `privacy.go:24`, `eval.go:22`, `collector.go:411`.
   - `token.Claims.Type` (`G/token/jwt.go:20`) stays a string, the wire form of the token; `resolve` converts it without changing case. `collector.go:440-449` switches on the constants of `auth` and keeps trim and lower case.
   - `G/edge/collector.go:64-95`: the map comes from the values of `analyticsv1.EventType` through `enumtext.Of`, plus the three GA4 aliases (`view_item`, `select_item`, `view_item_list`). All 22 values are accepted today, so nothing is added. `:99-100`: both sets come from `AiSurface` and `AiAction`. `:310-311,317-329`: fill the typed fields beside the text.
   - `G/edge/cockpit_analytics.go:116,117,130`: read `health`, `issues` and `tracked_type` and write the same JSON words from them. An unspecified or unknown value gives `UNSPECIFIED`, never `OK`, so the admin app shows "Không xác định". `testdata/cockpit.golden.json` does not change; the fakes in `cockpit_contract_test.go:53-57` and `cockpit_test.go` get the typed fields as input.
   - `G/edge/cockpit.go:224,229,253` and `cockpit_prometheus.go:53,60,62,65`: `HEALTHY`, `DEGRADED`, `IDLE`, `NO_DATA`, `UNKNOWN` become a type `ServiceState`; the field `ServiceHealth.Status` has it.
   - `G/edge/realtime.go:116,119,136,140,144` and `G/chatfeed/feed.go:127`: room kinds `global`, `listing`, `user`, `chat`, `ops` as one type. `stream_lifetime.go:106-111`: type for `session_revoked` and `token_expired`. `http.go:68-85`: the words come from `connect.Code…String()`.

7. **Engagement and chat.**
   - `E/store/report.go:115,116,122,135,149,187,207` hold `'OPEN'`. Lines 116, 122, 135 and 149 depend on the partial index `uq_reports_open_reporter_target`, the only index that starts with `reporter_id`: build their text from `ReportStatusOpen`. Lines 115, 187 and 207 take a parameter; the guard does not see line 115 (`VALUES`).
     A plan test with `EXPLAIN (GENERIC_PLAN)` for the insert, the count and the lookup, as in `contexts/growth/referral/internal/store/index_plan_pg_test.go`.
   - `E/store/report.go:24-28` and `dispute.go:36-41` store upper case: a test walks both proto enums and compares with the upper case of `enumtext.Of`. The four hand-written maps in `E/rpc/reports.go:93-115` and `disputes.go:205-233` become `enumtext` with that case. An unknown value keeps its result of today ("" or UNSPECIFIED).
   - `E/engagement/report.go:91` `"LISTING"`: type `ReportTarget`, also for `Report.TargetType` (`E/store/report.go:35`). `E/engagement/dispute.go:136-141`: `enumtext.Of`. The audit metadata keeps its case: upper for reports (`report.go:125`), lower for disputes (`dispute.go:194`).
   - Aggregate names of the outbox become constants: `Listing` (`E/store/engagement_pg.go:46,73`, `review.go:158,261,378`), `Seller` (`follows_pg.go:30,52`), `Dispute` (`dispute.go:209`), `ChatThread` (`H/events/publisher.go:81`).
   - `H/chat/service.go:20-24,152,161,208-217`, `H/store/chat.go:44`, `H/rpc/chat.go:182,247`: `chatv1.MessageType` in place of `int32` and the `iota` copy. Bind and scan `int32` in `store/chat.go:215,264,297`, as `dispute.go` does for the ruling, because the generated type has a `String` method.

8. **Leftovers of wave 2 in `eval`**, added to `V/code`.
   - Audience: `V/rpc/createbatch.go:60-69` takes the stored word from `enumtext.Of` of `evalv1.Audience` (`synthetic`, `real`, `both`); `NewBatch.Audience` (`V/store/items.go:86`) gets a type.
   - Trace tags `assistant`, `synthetic`, `guard_fail`, `guard_error` and the prefixes `arm:`, `feature:`, `scenario:` as constants: `V/review/stub.go:18-20`, `V/snapshot/poller.go:20,121,132`, `V/sampling/sampling.go:36,38`, and in SQL `V/retention/sweep.go:36`, `V/analytics/analytics.go:220,270,274`, `V/store/gold.go:18`, `V/store/items.go:67`. The empty guard verdict `none` (`poller.go:126`) too.
   - Event actions: `V/analytics/analytics.go:16,134-141` and `parquet.go:79-90` get a type `EventAction`; the event types read from the export come from `analyticsv1.EventType`.

**Stays text, with the reason.** Full message names such as `platform.order.v1.OrderPaidEvent`: `contracts/event_types_contract_test.go` finds them as literals. Refusal reasons (`REVIEW_TEXT_REFUSED`, `PROMOTION_UNAVAILABLE`, `FLASH_BUYER_LIMIT`): codes of the shared table. Recommendation tiers (`A/query/duckdb.go:270`): held to `recommendation-tiers.json`. `(none)` and `(direct)`: words of GA4. `erased` and `redacted`: masks, not states. SQLSTATE `23505`, the Prometheus answer `success`, permission scopes. The sentences of `QuickReplies` (`H/chat/service.go:224-231`) belong to C5.

**Spec.** OpenSpec change `typed-tracking-codes`: deltas on `tracking-data-quality` (the report has enums; an unknown health never reads OK), `analytics-experiment-reports` (typed surface) and `edge-tracking-collector` (typed payment method and delivery tier beside the text). `FEATURES.yaml` of contracts, analytics and gateway; README of analytics and gateway where they list the fields.

**Shared files and their owner.**

| File | Owner | The others |
|---|---|---|
| `contracts/**`, `packages/go/pkg/sqlguard/**` | C4c | C6 and L4 do not edit them |
| `apps/admin/**`, with `TrackingQualityPanel.tsx`, `CockpitView.tsx`, `AiSurfacesPanel.tsx`, `domain/codeLabels.ts`; `packages/web/contract/src/views/**` | C6 | C4c edits no web file; the JSON of the cockpit is the border |
| `units.yaml`, `compose.yaml`, `infra/**`, `tools/ci/**`, `G/config/**` (CORS) | L4 | C4c does not edit them |

The generated code of the contract is not in git; each worktree runs `make proto`.

**Done when.**
- [ ] Seen red first: the new cases of `sqlguard`, its tests in analytics, engagement and eval, the contract tests without the three allow entries, the report test for `health` and `issues`.
- [ ] `make check` with stores and nothing skipped for `contexts/analytics/analytics`, `edge/gateway`, `contexts/community/engagement`, `contexts/messaging/chat`, `contexts/ai/eval`; the tests of `packages/go/pkg/sqlguard` and of `contracts`; the units that already call `sqlguard` stay green.
- [ ] `buf lint` and `buf breaking` are green; `make proto` and `contracts/consumer_codegen_test.sh` build every consumer.
- [ ] `cockpit.golden.json` and `ga4-event-names.json` have no diff; no assertion on stored or published text changed.
- [ ] A search for `ptype == "` and `status *= *'OPEN'` in non-test Go of the four services finds nothing.
- [ ] `tools/ci/parts.py repo` is green.
- [ ] Named for the e2e run on `dev`: `ops/cockpit_metrics`, `admin/cockpit_real_data`, `admin/moderation_team`, `admin/insight_and_referral_teams`, `journeys/buyer_full_funnel_journey`, the features in `tracking`, `analytics` and `chat`, the listing reports and the disputes.

**Release.** `analytics` and `gateway` together: the gateway reads `health` from analytics, and analytics reads `payment_method` from the gateway. `engagement`, `chat` and `eval` in any order.

#### C4c: decisions and corrections

They win over the text above. Each correction was read in the code by a second reader.

**Decisions.** `payment_type` and `shipping_tier` become typed fields and the text stays filled. `ServiceState` is a Go type, not a proto enum. Point 8 (eval) stays in this package. The deprecated texts stay filled; a later change removes them.
Events already on the topic have only the text, so analytics reads the typed field and falls back to the text when it is unspecified. The row type of the cockpit keeps the lower-case `unspecified`; only `status` reads `UNSPECIFIED`.
The audit metadata of a dispute with an unknown ruling keeps the number of today. No new row in `refusal-reasons.json`. The base already holds the logistics service, so `cockpit.golden.json` has its row and gets no diff from this package.

Wrong above:

- contracts/platform/analytics/v1/aidata_compat_test.go:122-125 with dsShape (contracts/platform/analytics/v1/discovery_compat_test.go:158-181): TestAiData_ReportMessagesShape compares AiSurfaceRow EXACTLY and fails on 'unexpected field'. Adding ai_surface = 7 turns it red. The draft says existing assertions stay (type conversion or extra typed input only), and this file is not in the write set. Allow this one edit explicitly and add contracts/platform/analytics/v1/*_test.go. TrackingTypeQuality is only checked against a baseline (dsKeepsBaseline), so it is safe.
- Point 6, edge/gateway/internal/edge/cockpit_test.go:503-504 and the assertion at :526 use event types 'listing_view' and 'search', which are no EventType values. If the cockpit builds event_type from tracked_type, first["event_type"] cannot be "listing_view", so an assertion must change. This contradicts 'fakes get the typed fields as input' and 'existing assertions stay'. Name the change of input and assertion (for example VIEW / view).
- Point 6: 'An unspecified or unknown value gives UNSPECIFIED' for tracked_type breaks the rule that the JSON of /api/admin/metrics keeps every byte. A stored type outside the enum is written 'unspecified' in lower case (analytics internal/events/tracking.go:129), sent in event_type and copied by cockpit_analytics.go:130. For the row type the word must stay 'unspecified' (or fall back to the text); UNSPECIFIED fits only status.
- Point 3: the new type name `ledgerState` in A/ga4relay/ledger.go collides with the test helper `func ledgerState(t, l, orderID)` in contexts/analytics/analytics/internal/ga4relay/ledger_test.go:80, same package `ga4relay` (also called in ledger_test.go:145 and relay_test.go:813). The test package will not compile. Use another name, for example relayState.
- Point 6, edge/gateway/internal/edge/http.go:68-85: 'the words come from connect.Code...String()' is wrong for `ok` (:71). connect has no OK code (codes start at CodeCanceled = 1), so Code(0).String() is not "ok". `ok` needs its own constant, shared with interceptors.go:228 (`code := "ok"`), which the draft does not list. The default `http_<status>` (:83) also stays text.
- Point 4: 'The queries are already built with Sprintf' is false for A/warehouse/duckdb/erase.go:118-125. Those are concatenations around `const tr`, so an indexed verb does not apply. Concatenate the constant or bind it as a further `?` in the right position.
- Point 4: indexed verbs cannot simply be added to queries that use plain %s. In Go a plain %s after '%[3]s' takes argument 4, not 1. SellerFunnel (A/query/duckdb.go:33-45), ChannelFunnel (:406-419), AiSurfaceReport (A/query/reports.go:198) and the identity and resolved views (A/warehouse/duckdb/schema.go:223-238) use plain %s after the place of the literals. All their verbs must become indexed. The number is also not always 3: RetentionCohorts already uses %[1] to %[5] and the weekly query %[1] to %[3].
- Point 5: A/events/tracking.go:69-70 would read only payment_method and delivery_tier. Events already on the topic or replayed, produced by the old gateway, carry only the text (fields 23 and 24), so their stored payment_type and shipping_tier become empty. This breaks 'rows in DuckDB keep every byte'. Releasing both services together does not cover the backlog. Read the typed field and fall back to the text when it is unspecified.
- Point 7, E/engagement/dispute.go:136-141: enumtext.Of is not equal for an unknown ruling. Today r.String() writes the number ("99") in the audit metadata; enumtext.Of gives "". The ruling is not validated on the way in (E/rpc/disputes.go:125 passes req.GetRuling() straight on). The sentence 'an unknown value keeps its result of today' covers only the four status maps. Refuse unknown rulings or state the difference.
- 'Done when' searches are too weak. `ptype == "` misses `ptype != "user"` (auth.go:152, policy.go:107, realtime.go:137), the literals `ptype: "anonymous"` (interceptors.go:220, http.go:105, forward.go:185) and `case "user", "service"` (principal_log.go:13). `status *= *'OPEN'` misses `status <> 'OPEN'` (E/store/report.go:207) and `VALUES (...,'OPEN'` (:115).

Missing above:

- edge/gateway/internal/edge/realtime.go:185: `room = "global"`, the default room of ServeHTTP. The draft lists only :116, :119, :136, :140, :144 for the room kinds.
- contexts/community/engagement/internal/store/storetest/report.go:29: `rep.TargetType = "LISTING"` (and :32 `rep.ReasonCode = "scam"`), not a _test.go file, the same case as querytest/memory.go that the draft does list. Must use the new ReportTarget constant.
- contexts/messaging/chat/internal/events/publisher.go:54: `chatv1.MessageType(msg.MessageType)` becomes a needless conversion once store.ChatMessage has the type. The draft names only publisher.go:81 and rpc/chat.go:182,247.
- edge/gateway/internal/edge/collector.go:209: the prefix `"anon:"` for the visitor key is a second raw copy of the word in the gateway. The draft makes one constant only in the warehouse package of analytics. Say whether it stays (it feeds the deterministic event id, so the bytes must not change).
- contexts/ai/eval/internal/snapshot/poller.go:21,148: `humanPrefix = "human"` decides by the prefix of a score name. It is next to the listed tags but the draft does not say if it moves to V/code or stays.
- OpenSpec: openspec/specs/docs-ai-data-contract/spec.md:60 is the requirement that specifies the report messages including AiSurfaceRow, and aidata_compat_test.go is its proof ('Message fields sit at the specified numbers'). The draft has deltas only on tracking-data-quality, analytics-experiment-reports and edge-tracking-collector; a delta for docs-ai-data-contract is needed.

### C6. One label table per enum and language

**Goal.** The words of an enum stand once per language in `packages/web/contract/src/views/labels/vi.ts` and `en.ts`. Mappers return codes, screens look up the words, and a value that the build does not know never reads as a normal state. A later language switch changes one argument.

**Checked on `feat/typed-codes-wave-2` (`300d1e79f`).** No app and no shared package has an i18n mechanism: no library, no locale file, `<html lang="vi">` is fixed in the three `layout.tsx`. So this package makes the first one, a typed table and one function, without a dependency. The precedent is `texts/{keys,catalog,vi}.py` of C7: a language argument with `vi` as default.

**Files that wait for step M4 of the money design; do not edit them here:**

| File | What it holds |
|---|---|
| `packages/web/contract/src/views/orders.ts:74,122,171-191,229-244` | order, shipment and return status; logistics replaces the shipment part |
| `packages/web/contract/src/views/payment.ts:41-88` | payment method, payment status, transfer of a refund. `:46` names a real wallet brand |
| `packages/web/contract/src/views/ledger-labels.ts:8-31` and its re-exports `apps/seller/src/features/seller/domain/ledgerLabels.ts`, `apps/admin/src/features/finance/domain/ledgerLabels.ts` | wallet entry type and status; the money steps add types |
| admin: `features/admin/RefundsView.tsx`, `domain/refundParams.ts:40-70`, `domain/payoutParams.ts:3-7`, `lib/gateway/payments.ts:80-86,123,128-131`, `lib/gateway/orders.ts:141,198-201`, `features/finance/PaymentView.tsx`, `features/orders/**` (`domain/orderFilters.ts:16-54`, `domain/orderLabels.ts:9-28`, `domain/orderRules.ts:9`), `features/admin/CodFlagsView.tsx:16`, `domain/codFlagParams.ts:1-4`, `lib/gateway/codFlags.ts:50` | refund reason and status, payout filter, refund source, order and return filters, saga steps, cash on delivery flags |
| seller: `features/seller/domain/payout.ts:21-33`, `lib/gateway/payment.ts:141-157`, `domain/{returnRefund,fulfilment,ordersList}.ts`, `SellerReturns.tsx`, `OrderDetailView.tsx`, `features/order/**`, `app/seller/orders/**` | payout, return and order status |
| buyer: `features/order/**` (`OrderTimeline.tsx:14-29`, `domain/paymentOptions.ts:21-45`, `domain/paginateOrders.ts:15-22`, `domain/orderDetail.ts:15-21,65-85`, `ReturnRequestModal.tsx:16-21`, `refusals.ts`), `features/payment/**` | saga steps, payment options (`:30-32,36` name real brands), order tabs, cancel reasons, return reasons |

They move in a short follow-up C6b after M4, with the same function and the same test.

1. **The mechanism.** New `packages/web/contract/src/views/labels.ts` (path `@fe-platform/contract/views/labels`, the export pattern of `package.json:15` covers it) beside the folder `labels/`:
   - `labels/types.ts`: `interface Labels`, one field per set, each `Record<keyof typeof SomeEnum, string>` with **type-only** imports of the enums, plus `unknown: string`. Keys by name and not by number keep the generated messages out of client bundles, which `docs/frontend/adr/FE-0010...md:35` asks for. `labels/vi.ts` and `labels/en.ts` are each one `const` of type `Labels`, so a missing value fails `tsc`.
   - `type Language = "vi" | "en"`, `DEFAULT_LANGUAGE = "vi"`, and `labelOf(set, code, language = DEFAULT_LANGUAGE)`. `code` is the name of an enum value in any case, or `undefined`; a caller with a number passes `CampaignStatus[value]`. An own key gives its text. Anything else gives the text of `UNSPECIFIED`, or `unknown` when that text is empty.
   - `unknown` is "Không xác định" and "Unknown". "Chưa xác định" and "Không rõ" go, except in the files that wait. A set may keep a longer text, for example "Lý do không xác định".
   - Two sets have no proto enum and are keyed by their TypeScript union: `voucherState` (`views/vouchers.ts:28`) and `serviceHealth` (the JSON of the cockpit).
2. **Tables that move out of `packages/web/contract/src/views`.** The exported functions stay as thin calls of `labelOf` with an optional language, where callers exist.

   | Set | Today |
   |---|---|
   | KYC document type, reject reason | `kyc.ts:6,13` |
   | moderation reason, screen flag | `moderation.ts:7,37` |
   | dispute status, ruling | `disputes.ts:31,39` |
   | voucher refusal | `voucher-refusals.ts:3` |
   | discount type, voucher scope, voucher state | `vouchers.ts:6,17,35` |

3. **Tables that move out of the apps, one set each.**

   | Set | Copies today | Words that stay |
   |---|---|---|
   | `ListingStatus` | seller `domain/listingStatus.ts:18-37`, `StatusTag.tsx:14`; `domain/kpi.ts:36`, `form/StatusSection.tsx:9` | seller; add DELETED "Đã xóa" |
   | `VerificationStatus` | admin `KycLabels.tsx:13`, `KycQueueView.tsx:16-20`; seller `domain/verificationStatus.ts:34-47` | seller, because e2e reads them |
   | `CampaignStatus` | admin `CampaignRow.tsx:22`, `CampaignListView.tsx:13-19`; seller `app/seller/marketing/page.tsx:29-35`, `lib/gateway/promotion-marketing.ts:160-173`, `marketing/testRows.ts:24` | admin |
   | `PlanTier` | admin `PlansView.tsx:6`; seller `lib/gateway/promotion-subscription.ts:45-56` | equal |
   | `AdCampaignStatus` | seller `lib/gateway/promotion-ads.ts:31-44` | as is |
   | `VoucherScope` | admin `vouchers/domain/voucherFormat.ts:5`; contract `vouchers.ts:17` | admin ("Cửa hàng") |
   | `ShopStatus` | admin `shops/domain/shopParams.ts:6`; seller `ShopStatusCard.tsx:54` | admin |
   | `ShopTheme` | seller `ShopProfileForm.tsx:26` | as is |
   | `UserStatus` | admin `domain/userStatusLabel.ts:3`, `staff/domain/statusLabel.ts:3` | equal |
   | `UserStatusReason` | admin `domain/codeLabels.ts:21`; UNSPECIFIED stays empty, as the spec says | as is |
   | `TrackingHealth`, `TrackingIssue`, service health | admin `domain/codeLabels.ts:44,52,57` | as is |
   | `ReportStatus` | admin `ReportRow.tsx:15`, `ReportsView.tsx:22-26` | equal |
   | `DisputeStatus` as filter | admin `DisputeCasesPanel.tsx:22-27` ("Chờ xử lý") | the table ("Đang chờ xử lý") |
   | `ReferralRewardStatus` | admin `domain/referralRewardParams.ts:8-13`; buyer `app/(shop)/account/referral/page.tsx:25-30` | two sets, staff and buyer |
   | `ReferralHoldSignal` | admin `domain/referralRewardParams.ts:15` | as is |
   | `ReferralRewardReason` | buyer `lib/gateway/referral.ts:67-71` | as is; the unknown text stays "Phần thưởng giới thiệu", as the spec says |
   | `XuEntryKind` | admin `finance/XuLiabilityCard.tsx:6`; buyer `app/(shop)/account/xu/page.tsx:27` | buyer |
   | `KycRejectReason` as advice | seller `domain/verificationStatus.ts:16-28` | a second set, `kycRejectAdvice` |
   | `AlertType` | buyer `AlertSubscriptions.tsx:21`, `components/alerts/AlertToggle.tsx:22` | equal |
   | `ShareTargetType` | buyer `account/referral/SharedLinks.tsx:8` (the paths stay there) | as is |
   | `ConsentPurpose` | buyer `privacy/ConsentHistory.tsx:3` | as is |
   | `ReviewSentiment` | buyer `review/AiReviewSummary.tsx:8` (the colours stay there) | as is |
   | `DiscountType` as tab | buyer `voucher/domain/tabs.ts:9-10` | the table |

   Colours, icons and paths stay in the apps, keyed by the code. A filter or tab list takes its text from `labelOf`; "Tất cả" and other entries that are no enum value stay in the screen.
4. **Mappers return codes.** The text fields go from the views: `statusText` and `rulingText` (`disputes.ts:25,27`), `scopeText` and `discountTypeText` (seller `lib/gateway/promotion.ts:68,71`, buyer `lib/gateway/promotion.ts:55,58`), `stateText` and `statusText` (`promotion-marketing.ts:83,157`), `statusText` (`promotion-ads.ts:27`), `tierText` (`promotion-subscription.ts:19,28,41`),
   `reason` of a referral reward (buyer `lib/gateway/referral.ts:44`), `screenFlags` as text (admin `lib/gateway/moderation.ts:74`). The component that shows the value calls `labelOf`. `statusText`, `methodText` and `paymentMethodText` of orders and payments wait. Existing name unions ("open", "OPEN", "scheduled") may stay: they are codes, and `labelOf` reads them.
5. **An unknown value stays unknown.** Each line is red first with the number 99:

   | Mapper | Today | After |
   |---|---|---|
   | `packages/web/contract/src/views/shops.ts:39,56` | unknown shop reads `active` | `unknown`; `ShopSaleStatus` gets it. Seller `ShopStatusCard.tsx:53-72` offers neither close nor reopen; the buyer shop page stays open |
   | admin `lib/gateway/kyc.ts:61-65` | unknown KYC status reads `PENDING` and offers a decision | `UNKNOWN`, no controls (`KycQueueView.tsx:84`) |
   | seller `domain/verificationStatus.ts:44` | "Chưa gửi hồ sơ" | "Không xác định", and no upload form (`VerificationPanel.tsx:20`) |
   | buyer `lib/gateway/referral.ts:60-65` | unknown reward reads `PENDING` | `UNKNOWN`, neutral |
   | `views/listings.ts:70-87` | DELETED and unknown both read `unspecified`, field type `string` | a union `ListingStatusName` with `deleted` and `unspecified` apart |
   | `views/disputes.ts:52-56,73` | an unknown ruling is hidden like "no ruling yet" | `UNKNOWN` with its text; UNSPECIFIED stays empty |
   | buyer `lib/gateway/xu.ts:88`, admin `lib/gateway/xu.ts:21-25` | `OTHER`, "Thay đổi khác" or "Nguồn khác" | `UNKNOWN` |
   | buyer `ConsentHistory.tsx:22` | prints the raw code | the unknown text |
   | buyer `AlertSubscriptions.tsx:28` | "Thông báo" | the unknown text |
   | seller `marketing/VoucherTab.tsx:23-27` | unknown discount type reads as an amount in ₫ | the unknown text |
   | admin `shops/ShopsView.tsx:89` | "—" | the unknown text |

   Theme `default` for an unknown theme (`shops.ts:54`), group `system` for an unknown notification type and the defaults of URL filters stay: they choose a layout or a query, not a statement about data.
6. **The test that walks every enum**, new `views/labels.test.ts`. A map from each set to its `proto3.getEnumType(...)` must have exactly the keys of `Labels`. For every set and both languages: the keys equal the value names of the enum; each named value has a text without `_` and without its raw code; texts of one set differ, except in `kycRejectAdvice`;
   the number 99 and `undefined` read as unknown and never as a named value; no English text has a Vietnamese letter. `enum-coverage.test.ts` and `typed-sets.test.ts` keep their assertions; their dispute, report and listing cases read the text through `labelOf`.
7. **Specs and docs.** OpenSpec change `one-label-table` with a delta on `typed-app-values`: "People read a Vietnamese label for a closed value" becomes a table per language with Vietnamese as default; "The apps do not guess" adds shop, KYC, referral reward and dispute ruling; "One code reads with the same words in every app" adds the sets of point 3 whose words change.
   Move the `VERIFIED BY` lines of removed tests. Entries in `FEATURES.yaml` of the three apps, beside the `typed-app-values` ones. One line on labels in ADR FE-0010 and in `packages/web/AGENTS.md`.

**Not here.** Page copy, toasts, form errors, number and date formats; the refusal maps by reason; staff permissions and the audit catalogue (`staffPermissions.ts`, `auditCatalogue.ts`, changed by L1); eval lists (C7); notification title, body and type groups, and plan bullets (C5); a language switch on screen.

**Shared with the lanes that run beside it.**

| File or contract | Owner | Rule |
|---|---|---|
| `labels.ts`, `labels/**`, `packages/web/contract/src/views/**` | C6 | L4 keeps its parcel tables inside `apps/shipping`, in the same form (`Record<keyof typeof ParcelState, string>`, `vi` and `en`). They move here when buyer and seller show parcels (L5) |
| JSON of `GET /api/admin/metrics` | C4c | `status` stays `OK` or `DEGRADED`, `reasons` stay lower case (`stale`, `ga4_missing`), service health stays as it is, also when the gateway reads the typed fields. `TrackingQualityPanel.tsx:107` compares with `OK` |
| `packages/web/contract/buf.gen.yaml`, `packages/web/session/**`, root `package.json`, `package-lock.json`, compose, `units.yaml`, `CODEOWNERS` | L4 | C6 adds no dependency and no proto folder |
| `contracts/**`, `edge/**`, all Go | C4c (L4 for what its app needs) | C6 edits none |
| `typed-app-values/spec.md` | integrator, at the archive | each lane writes only its own change folder |

**Done when.**
- `labels.test.ts` is red without the tables, and each row of point 5 is red on the code of today. The report quotes both.
- `grep -rnE '(Chưa|Không) (xác định|rõ)' apps packages/web/contract/src` without tests finds only `labels/vi.ts`, the files that wait, and texts that are no enum value (`payout-banks.ts:22`, `campaignForm.ts:113`, `security/page.tsx:46`, `campaignMessages.ts:25`, `dispute/actions.ts:19`).
- `git diff --name-only` against the base names none of the files that wait.
- `tsc`, `biome`, the boundaries check and the tests of the three apps and `packages/web` pass through `buildlock.sh`; `parts.py repo` is green; `openspec validate one-label-table --strict` passes.
- Changed assertions are listed. Expected are only the removed text fields, the words of point 3 and the rows of point 5.
- E2e to run on `dev` after the merge: `seller/kyc_upload`, `admin/kyc_queue`, `frontend/admin_cases_ui`, `frontend/dispute_cases_ui`, `frontend/seller_ads_ui`, `frontend/user_enforcement_ui`, `seller_marketing_hub`, `ops/cockpit_metrics`. The words that their steps read today do not change.

**Touches.** `packages/web/contract/src/views/**` without `orders.ts`, `payment.ts`, `ledger-labels.ts`; the app files of points 3 to 5, their callers and tests; `openspec/changes/one-label-table`; `FEATURES.yaml` of admin, seller, buyer; `packages/web/AGENTS.md`, ADR FE-0010.

#### C6: decisions and corrections

They win over the text above. Each correction was read in the code by a second reader.

**Decisions.** Staff and sellers read the words of the seller for the KYC status. In the other sets the words of admin win, except xu entries, where the words of the buyer win. Two tables for one enum only for the KYC reject reason (advice) and the reward status (staff, buyer).
`ledger-labels.ts`, the payout tables and the cash on delivery flags wait for C6b. Brand names in payment texts belong to the money design and C6b; the footer of the buyer app is out of scope. Refusal maps by reason stay as they are.
The test that walks the enums leaves out `platform.logistics.v1` and names `views/parcels.ts` as its place. `UNKNOWN` is a value of what a view shows, never of a type that a form or a filter sends. Filter lists are explicit and get no new entry.
`ReturnRequestSection.test.tsx` may change its dispute fixture, although it lies below `features/order`. C6 writes no delta on `tracking-data-quality`.

Wrong above:

- DisputeRulingName is also the WRITE type. Point 5 makes the ruling `UNKNOWN`, but `Exclude<DisputeRulingName, "">` is the input of apps/admin/src/features/dispute/actions.ts:26 and apps/admin/src/lib/gateway/disputes.ts:135, and the form state in apps/admin/src/features/admin/DisputeCasesPanel.tsx:70. Adding UNKNOWN to that union makes it a value staff can send. Put UNKNOWN only on `ViewDispute.ruling` (packages/web/contract/src/views/disputes.ts:26), as `status` does with `DisputeStatusName | "UNKNOWN"` at :24.
- Same trap for KYC. `KycStatusName` (apps/admin/src/lib/gateway/kyc.ts:23) is both the row status and the filter argument (:88) and the key of `STATUS_ENUM` (:55). UNKNOWN must go only on `KycSubmissionView.status` (:29), not on the union. `KycStatus` in domain/kycParams.ts:1 must stay at three values.
- Point 6 says enum-coverage.test.ts keeps its assertions. It cannot: the listing case asserts `DELETED: "unspecified"`, and point 5 maps DELETED to `deleted`. List it as a changed assertion.
- Point 1 types every set as `Record<keyof typeof Enum, string>`, but the `screen flag` set of point 2 is a table of functions with parameters: packages/web/contract/src/views/moderation.ts:37-42 builds `Từ khóa: ${flag.keyword}` and `AI: ${moderationReasonText(flag.reason)}`. It does not fit `Labels`. The package must say how: a prefix or template per source, with composition kept in `screenFlagText(flag, language)`.
- Point 4 removes `screenFlags` as text without naming the new shape. apps/admin/src/features/admin/ModerationQueueView.tsx:1 is a client component, so the mapper (apps/admin/src/lib/gateway/moderation.ts:74) must return a plain object {source, keyword, reason} and not the protobuf `ScreenFlag` class.
- `labelOf` takes the code in any case, but `voucherState` is keyed in lower case (packages/web/contract/src/views/vouchers.ts:28-33) and the enum sets in upper case. A plain upper-casing before the own-key check would make every voucher state read as unknown. Fix the key form (upper-case keys for voucherState too) or say that the lookup compares without case.
- ListingStatus: 'add DELETED' is right only for the label table. apps/seller/src/features/seller/domain/listingStatus.ts:39-49 derives LISTING_STATUSES and LISTING_STATUS_OPTIONS from the same table, so DELETED there would become a filter option and an accepted URL value. openspec/specs/typed-app-values/spec.md:135-138 fixes the filter at six statuses. State that the filter list stays at six.
- ShopStatus: apps/admin/src/features/shops/ShopsView.tsx:47 builds the filter from `Object.entries(SHOP_STATUS_LABELS)` and domain/shopParams.ts:22 validates the URL with `Object.hasOwn` on it. If the table becomes the shared set, UNSPECIFIED becomes a filter option. An explicit list of three is needed.
- Point 5, admin ShopsView.tsx:89: only the text is fixed. The actions column at :96-108 still draws ShopRowControls with `suspended={s.status === "suspended"}`, so an unknown shop is offered `Tạm dừng`. The draft extends 'The apps do not guess' to shops, and that requirement says that an unknown status offers no action.
- Held table: views/orders.ts:171-191 starts at `fmtTs` (:171-174), which is a date helper. The shipment status table is :176-191.
- Held table: the brand lines of apps/buyer/src/features/order/domain/paymentOptions.ts are :30-32, :36 AND :42 (a card title with two real brands). Question 5 gives only :30-36.
- Point 1 says 'fixed in the three layout.tsx'. There is a fourth: packages/web/template/app/layout.tsx:18 is `<html lang="en">`, and L4 copies the template. The claim 'no i18n mechanism' itself holds.
- The grep of 'Done when' does not do what it says. `(Chưa|Không) (xác định|rõ)` is case-sensitive, so it never matches packages/web/contract/src/views/payout-banks.ts:22 (`Ngân hàng không xác định`) or apps/buyer/src/app/(shop)/account/security/page.tsx:46 (`Thiết bị không xác định`), which the draft lists as expected hits. It also misses `Loại giấy tờ không xác định` (kyc.ts:7), `Lý do không xác định` (kyc.ts:14, moderation.ts:8) and `Cờ không xác định` (moderation.ts:38). Use -i or correct the list.
- 'Expected changed assertions' is incomplete: the wording change for XuEntryKind breaks apps/admin/src/app/admin/xu/page.test.tsx:52 (`Giới thiệu bạn bè` becomes `Thưởng giới thiệu bạn bè`), and that file is not in the write set.

Missing above:

- Label copy, DiscountType: apps/admin/src/features/vouchers/CreateVoucherForm.tsx:195-196 (`Theo phần trăm`, `Số tiền cố định`) and apps/seller/src/features/seller/marketing/ShopVoucherForm.tsx:104-105 (`Phần trăm (%)`, `Số tiền (₫)`). Neither file is in the write set. Convert them or name them as an exception.
- Label copy, DisputeRuling: the options of apps/admin/src/features/admin/DisputeCasesPanel.tsx:184-185. The draft names only the filter at :22-27.
- Label copy, ReportStatus: apps/admin/src/features/admin/CloseReportDialog.tsx:89-90 (`Đã xử lý`, `Bác bỏ`, while the table says `Đã bác bỏ`). Not in the write set. e2e reads `Đã xử lý` there (e2e/tests/e2e/step_definitions/moderation_team_steps.py:111).
- Label copy, ConsentPurpose: apps/buyer/src/features/privacy/ConsentForm.tsx:19-35 and apps/buyer/src/features/consent/ConsentBanner.tsx:18,23,28 repeat `Phân tích`, `Tiếp thị`, `Cá nhân hóa`. The draft lists only ConsentHistory.tsx:3. Neither file is in the write set.
- packages/web/template is not mentioned at all: template/domain/order-status.ts:3-13 (an unknown status falls back to the raw code, `OrderStatus[status]`) and template/domain/payment-methods.ts:3-8 (:5 names a real wallet brand, :17 falls back to the raw code). They belong to the held order and payment sets, but L4 starts apps/shipping from this template, so say who changes or drops them.
- Real brands also stand in the footer of the buyer app, apps/buyer/src/components/shell/ConsumerShell.tsx:409,412,418,424, and in a comment at apps/buyer/src/features/engagement/FavoriteButton.tsx:9. Question 5 does not list them.
- Spec deltas: the change has a delta only on `typed-app-values`, but other specs fix words that point 3 or the unknown rule changes: openspec/specs/seller-marketing-hub/spec.md:135,140,224 (`Sắp diễn ra`, `Đang diễn ra`) and openspec/specs/seller-listing-status-ui/spec.md:19 (an unknown listing tag reads `Chưa xác định`). Both need a delta.
- Spec: the requirement `Staff read words, not codes` (typed-app-values/spec.md:336-350) is VERIFIED BY apps/admin/src/features/admin/domain/codeLabels.test.ts, and so are apps/admin/FEATURES.yaml:44,64. If the tables leave codeLabels.ts, those lines must move. The draft names three other requirements only.
- Write set, tests that break `tsc` or an assertion: apps/admin/src/app/admin/listings/page.test.tsx:50 (`screenFlags: string[]`), apps/admin/src/app/admin/xu/page.test.tsx:52.
- Write set, stale fixtures of removed fields (cast `as never`, so they do not fail but should be cleaned): apps/seller/src/app/seller/accounts.test.tsx:194,201,208,213 (`tierText`) and apps/seller/src/features/seller/SellerForms.test.tsx:212 (`statusText`).
- Write set, not named explicitly though they hold the removed voucher fields: apps/buyer/src/features/voucher/VoucherModal.test.tsx:33,36 and VouchersView.test.tsx:31,34,56. The entry names only VoucherCard.tsx and domain/tabs.ts 'and tests'.
- E2e list: `seller/seller_plans` is missing. e2e/tests/e2e/step_definitions/seller_plan_ui_steps.py:34 reads the tier words `Miễn phí`, `Pro`, `Premium`, and C6 rewrites where they come from. `customer_care_team_steps.py:88` also reads the dispute status (`Đang chờ xử lý`) on the customer page.

## Later waves, in outline

| Package | Content | Waits for |
|---|---|---|
| C5 | notifications as code and parameters; plan bullets, quick replies, erase masks outside the held files | C1; the money notices with M5 |
| C3 | what is left of the `order` SQL | M4 |
| C6b | the label tables of orders, payments, wallet and payouts; brand names in their texts | M4 |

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

## Later waves, in outline

| Package | Content | Waits for |
|---|---|---|
| C4c | analytics, gateway, engagement, chat: event names, principal types, report status, `TrackingHealth` | C1, C4a |
| C5 | notifications as code and parameters; plan bullets, quick replies, erase masks outside the held files | C1; the money notices with M5 |
| C6 | one table per enum and language, mappers return codes, unknown stays unknown | C1, C2 |
| C3 | what is left of the `order` SQL | M4 |

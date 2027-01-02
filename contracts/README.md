# The gRPC contract

The single source of truth of every message and RPC (rules: `docs/architecture/ARCHITECTURE.md`, ADR-0021).

## Contract

`contracts/` defines the RPCs: 25 `.proto` files under
`contracts/platform/<domain>/v1/`.

| Proto package | Services defined |
|---|---|
| `common` | shared messages (incl. `Principal`), no service |
| `events` | `EventEnvelope` only, no service (see Events) |
| `identity` | `AuthService`, `AddressService`, `SessionService`, `PublicProfileService`, `AccountAdminService`, `StaffService`, `PrivacyService`, `ConsentLookupService`, `AccountMailService` |
| `listing` | `ListingService` |
| `search` | `SearchService` |
| `engagement` | `EngagementService` |
| `order` | `CartService`, `OrderService` |
| `payment` | `PaymentService` |
| `promotion` | `VoucherService`, `FlashSaleService`, `SubscriptionService`, `SponsoredService` |
| `chat` | `ChatService` |
| `notification` | `NotificationService` |
| `audit` | `AuditService` |
| `referral` | `ReferralService` |
| `sharing` | `SharingService` |
| `verification` | `VerificationService` |
| `shop` | `ShopService` |
| `ai` | `AIService` |
| `analytics` | `AnalyticsQueryService` |
| `recommendation` | `RecommendationService` |
| `logistics` | `LogisticsService` (served by `logistics`) |
| `eval` | `LabelingService`, `EvalAdminService`, `FeedbackService` (served by `eval`) |

`OrderService` also declares `DecideReturn`, `ReportCashPaid`, `ConfirmCashReceived` and `CloseCashClaim`, and `order.proto`
the event `UndoDecided` (topic `order.events`, event id `undo-decided:<undo_id>`). `order` serves the four RPCs through the
gateway and produces `UndoDecided`, and `payment` consumes it.

`order` serves `OrderService.CreateGoodwillRefund` through the gateway and produces the events `ReturnChanged` and
`UndoProgressed`, which `notification` consumes. It fills `OrderReturn.kind`, `UndoDecided.borne_by`,
and `OrderReturnsClosed.all_goods_undone`, which `referral` reads.

`payment.proto` declares the event `UndoMoneyChanged`, the answer to an undo, and `order.proto` the event `UndoMoneyRepeated`
and `OrderService.RetryUndoBooking`, which the gateway forwards. `order` fills `UndoDecided.platform_voucher_goods`.
`testdata/undo-series.json` holds random orders with the undos that `order` decides for them; `order` writes it
(`UPDATE_GOLDEN=1`, `contexts/ordering/order/internal/events/undo_series_test.go`).

`order.proto` declares `UndoStage` (where a claim, a refund or a cancel is), `ReturnRejectReason`,
`OrderService.ListOrderUndos`, `QuoteUndo` and `ListUndoWork`, which `order` serves and the gateway forwards.
`UndoDecided`, `ReturnChanged` and `UndoProgressed` carry the stage. `notification.proto` declares the type
`MONEY`, `NotificationAudience` and the codes 100 to 118, which `notification` writes.

`payment.proto` declares the calls `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts` and
`GetOrderStatement`, which `payment` serves and the gateway forwards, and the events `PayoutChanged`, `SellerBalanceChanged`
and `UnmatchedMoneyChanged`, which `payment` produces on `payment.events`. `notification` consumes them and writes the codes
150 to 158 and 160 to 163 of `notification.proto`.

A return names its goods: `CreateReturnRequest` and `QuoteUndo` carry the kind of the claim, the lines with their units and a
reason, and `UndoDecided`, `ReturnChanged` and `OrderUndo` name the lines. `order.proto` also declares
`OrderService.RecordGoodsBack`, and `listing.proto` `ListingService.ReturnStock`, which only a service calls. `notification.proto` adds the codes 120 and 121 and the parameter `units`.

For a dispute, `order.proto` declares `OrderService.OpenDisputeHold` (internal, for `engagement`) and `CloseDisputeHold`
(staff), the stage, queue and staff action of an open hold, and what `OrderUndo` and `ReturnChanged` say about it.
`engagement.proto` declares the event `DisputeChanged` and the award of a `Dispute`, `payment.proto`
`GetWalletBalanceResponse.held_for_rulings`, and `notification.proto` the codes 130 to 137. `order` serves both calls, and the gateway forwards `CloseDisputeHold`.

Authorization is **not** declared in the proto. Each serving repo enforces scopes
(`RequireScopes`) on the `Principal` forwarded as `x-principal-*` gRPC metadata
(ADR-0003, ADR-0006). Consumers are all other units; each generates its own code from `contracts` (ADR-0021).

Lint and breaking rules (`contracts/buf.yaml`): `STANDARD` lint with
`ENUM_ZERO_VALUE_SUFFIX` excepted; `FILE` breaking plus the two rules that a deleted field needs its number and its name reserved, with one temporary exception (`ignore_only` of `FIELD_NO_DELETE` for the removed fields of `RequestPasswordResetResponse` in `identity.proto`; the next change of `buf.yaml` removes it). Evolution is additive only: never
remove or renumber a field (`docs/architecture/CONTRACT_VERSIONING_GUIDE.md`).

## Events

The contract defines only the wire envelope, `platform.events.v1.EventEnvelope`
(`contracts/platform/events/v1/events.proto`): `event_id`, `type` (fully qualified
proto name of the payload), `occurred_at`, `principal`, `traceparent`, `request_id`,
`payload` (bytes). Topic and key conventions are in ADR-0002 and ADR-0005 (for example
`listing.events`). It produces and consumes no events itself.

## Fixed sets

A value with a fixed set is a proto enum; services send the code and the reader writes the words. `fixed_sets_contract_test.go`
fails on a live text field whose name says it holds such a set (`status`, `type`, `reason`, `source` and the like) unless its
list names it with a reason. `typed_sets_contract_test.go` holds each deprecated text field to the typed field that replaced it.

## Shared lists

A list that several languages need and that is not a proto enum lives once under `contracts/testdata`. Tests of each side compare
their own copy with it.

| File | Compared by |
|---|---|
| `refusal-reasons.json` | the Go services and `ai` that send an `ErrorInfo` reason, the buyer, seller, admin and shipping apps; the audience `none` marks a reason that no app shows; `packages/web/contract` has Vietnamese and English words for every other row (`views/refusals`, tested against this table); `metadata` lists the keys a client may see, compared with the services (`refusal_metadata_contract_test.go`) and with the gateway |
| `audit-catalogue.json` | `packages/go/pkg/auditx`, `audit`, every service that writes an audit event, the admin app |
| `staff-permissions.json` | `packages/go/pkg/staffperm`, `identity`, the admin app |
| `undo-series.json` | `order` (writes), `payment` |
| `return-asks.json` | `contracts` (`return_lines_contract_test.go`), `packages/web/contract` |
| `payout-banks.json` | `payment`, `packages/web/contract` |
| `field-limits.json` | the services with a form limit (`testkit.CheckFieldLimits`, `ai` by pytest), `packages/web/contract` |
| `facet-groups.json` | the tag classifier of `ai`, the buyer app |
| `listing-events.json` | the consumers of `listing.events` |
| `categories.json` | `listing` (category table), `ai` (Magic Listing) |
| `recommendation-tiers.json` | `ai` (candidate ladder), `analytics` (fallback share) |
| `ga4-event-names.json` | `analytics` (view `ga4_events`), `packages/web/analytics` |
| `assistant-features.json` | `ai` (guard, classifier and its two scripts), `eval`, `langfuse-setup`, the admin app |
| `judge-criteria.json` | `eval`, `langfuse-setup`, the admin app |
| `undo-vectors.json` | `packages/go/pkg/undocalc` |

`contracts/admin-units` holds the provinces and wards of Vietnam, those of today and those before 2025-07-01 (its README names the
sources). Go units read it through the Go package in that folder, the apps through `@fe-platform/contract/admin-units`. The enum
`platform.identity.v1.Province` has the same codes; a test compares them.

`contracts/variant-options/options.json` is different: it is not test data. It holds the colours and sizes a seller can choose, their
labels and their categories. `listing` and `search` read it through the Go package in that folder, the apps through
`@fe-platform/contract/variant-options`. A change of the list is a change of this file. A removed value makes a stored variant
fail on its next save until the seller picks another.

## Build, test and lint

Requires `buf` (`brew install bufbuild/buf/buf`) and `docker`. The targets are in the root `Makefile`; run them from the repository root.

| Command | What it does |
|---|---|
| `make proto` | only the Go code, `packages/go/gen`, which every Go unit imports |

`buf generate` uses **remote BSR plugins** (`buf.build/...` in `contracts/buf.gen.yaml` and `buf.gen.languages.yaml`), so it
needs network. `contracts/gen` is a verification artifact.
The shared Go packages are `packages/go` in the root Go module (ADR-0023).

## Change it

Edit `contracts` additively, then run `make proto` (skill `proto-change`). The CI of `contracts` runs `buf lint`, `buf breaking` against the merge-base and the generation of the other languages (`buf generate --template buf.gen.languages.yaml`).
`contracts/wire_gates_test.sh` checks lint, breaking changes and renumbering; `contracts/consumer_codegen_test.sh`
generates and builds every consumer (run `npm ci` once at the repository root first).

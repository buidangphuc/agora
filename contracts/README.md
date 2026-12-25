# The gRPC contract

The single source of truth of every message and RPC (rules: `docs/architecture/ARCHITECTURE.md`, ADR-0021).

## Contract

`contracts/` defines the RPCs: 20 `.proto` files under
`contracts/platform/<domain>/v1/`.

| Proto package | Services defined |
|---|---|
| `common` | shared messages (incl. `Principal`), no service |
| `events` | `EventEnvelope` only, no service (see Events) |
| `identity` | `AuthService`, `AddressService`, `SessionService`, `PublicProfileService`, `AccountAdminService`, `PrivacyService`, `ConsentLookupService`, `AccountMailService` |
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
| `ai` | `AIService` |
| `analytics` | `AnalyticsQueryService` |
| `recommendation` | `RecommendationService` |
| `eval` | `LabelingService`, `EvalAdminService`, `FeedbackService` (served by `eval`) |

Authorization is **not** declared in the proto. Each serving repo enforces scopes
(`RequireScopes`) on the `Principal` forwarded as `x-principal-*` gRPC metadata
(ADR-0003, ADR-0006). Consumers are all other units; each generates its own code from `contracts` (ADR-0021).

Lint and breaking rules (`contracts/buf.yaml`): `STANDARD` lint with
`ENUM_ZERO_VALUE_SUFFIX` excepted; `FILE` breaking, with one temporary exception (`ignore_only` for the removed `RequestWalletPayout` in `payment.proto`; the next change of `buf.yaml` removes it). Evolution is additive only: never
remove or renumber a field (`docs/architecture/CONTRACT_VERSIONING_GUIDE.md`).

## Events

The contract defines only the wire envelope, `platform.events.v1.EventEnvelope`
(`contracts/platform/events/v1/events.proto`): `event_id`, `type` (fully qualified
proto name of the payload), `occurred_at`, `principal`, `traceparent`, `request_id`,
`payload` (bytes). Topic and key conventions are in ADR-0002 and ADR-0005 (for example
`listing.events`). It produces and consumes no events itself.

## Shared lists

<<<<<<< HEAD
Lists that units in several languages need live once in `contracts/testdata`. Tests of each side compare their own copy with the file.

| File | Read by the tests of |
|---|---|
| `categories.json` | `listing` (category table), `ai` (Magic Listing) |
| `recommendation-tiers.json` | `ai` (candidate ladder), `analytics` (fallback share) |
| `ga4-event-names.json` | `analytics` (view `ga4_events`), `packages/web/analytics` |
| `refusal-reasons.json` | the services that refuse with a reason, the three apps |
| `listing-events.json` | `listing`, `search` |
=======
A list that several languages need and that is not a proto enum lives once under `contracts/testdata`. Tests of each side compare
their own copy with it.

| File | Compared by |
|---|---|
| `refusal-reasons.json` | the Go services that send an `ErrorInfo` reason, the three apps |
| `audit-catalogue.json` | `packages/go/pkg/auditx`, `audit`, every service that writes an audit event, the admin app |
| `payout-banks.json` | `payment`, `packages/web/contract` |
| `facet-groups.json` | the tag classifier of `ai`, the buyer app |
| `listing-events.json` | the consumers of `listing.events` |
>>>>>>> feat/typed-sets-app

## Build, test and lint

Requires `buf` (`brew install bufbuild/buf/buf`) and `docker`. The targets are in the root `Makefile`; run them from the repository root.

| Command | What it does |
|---|---|
| `make contract-lint` | `buf lint` in `contracts` |
| `make contract-breaking` | `buf breaking` against `HEAD` of the **monorepo git root**, `subdir=contracts` |
| `make contract-check` | `contract-lint` + `contract-breaking` + `dashboards-check`. This is the merge gate |
| `make dashboards-check` | the Grafana gate, see `infra/compose/README.md` |
| `make contract-proto` | lint, breaking, then `buf generate`: Go into `packages/go/gen`, Python, JVM and TypeScript into `contracts/gen` (both gitignored) |
| `make proto` | only the Go code, `packages/go/gen`, which every Go unit imports |

`buf generate` uses **remote BSR plugins** (`buf.build/...` in `contracts/buf.gen.yaml` and `buf.gen.languages.yaml`), so it
needs network. `contracts/gen` is a verification artifact.
The shared Go packages are `packages/go` in the root Go module (ADR-0023).

## Change it

Edit `contracts` additively, run `make contract-check`, then regenerate in every consumer (skill `proto-change`).
`contracts/wire_gates_test.sh` checks lint, breaking changes and renumbering; `contracts/consumer_codegen_test.sh`
generates and builds every consumer (run `npm ci` once at the repository root first).

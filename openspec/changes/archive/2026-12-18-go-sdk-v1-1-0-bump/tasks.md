Shared contract for every packet:

- Record consumer (`consume.NewConsumer`) built for production: `RetryBudget: 25 * time.Second`, `MaxPollRecords: 1`, no `MaxAttempts`. Batch consumer (`consume.NewBatchConsumer`): `RetryBudget: 25 * time.Second`, no `MaxAttempts`, `MaxPollRecords` unchanged. Name the budget with one unexported constant per service.
- Untouched: consumers with `MaxAttempts: math.MaxInt32` (team-order), `resilience.Retry` policies, outbox relayer options, the GA4 client's 5 delivery attempts.
- Tests that wait for a dead-lettered record pass a budget of at most 500 ms through the constructor under test (add a parameter or option to that constructor when it has none; no env var, no config key, no package-level mutable variable).
- Spec deltas: `openspec/changes/go-sdk-v1-1-0-bump/specs/<capability>/spec.md`. A `## MODIFIED Requirements` block repeats the whole requirement with every scenario. A scenario whose title names an attempt count cannot be renamed in place: put the requirement under `## REMOVED Requirements` (with `**Reason**` and `**Migration**`) and `## ADDED Requirements` with the new titles. Every requirement keeps at least one negative scenario and its `VERIFIED BY` lines; renamed tests are renamed in `VERIFIED BY` too.
- `FEATURES.yaml` entries and README lines that quote a changed scenario or the SDK version follow the new text.
- Test command per service: `go build ./... && go vet ./... && go test ./...`, run through `~/.cache/agora-env/buildlock.sh`, then `make lint` in the service.

## 0. Bump (done by the orchestrator)

Owns: `team-*/go.mod`, `team-*/go.sum`, `platform-core/templates/_service-go/go.mod`, `platform-core/templates/_service-go/go.sum`.

- [x] 0.1 `go get github.com/buidangphuc/agora/platform-core/packages/go-sdk@v1.1.0 && go mod tidy` in the 16 services and the template; verify `go build ./...` in each

## 1. team-analytics

Owns: `team-analytics/**` except `go.mod` and `go.sum`; `specs/analytics-service-runtime/`, `specs/ga4-purchase-relay/`, `specs/tracking/`.

- [x] 1.1 Batch consumers (tracking, listing) take the 25 s budget; engagement, erasure and GA4 relay consumers take the record-consumer rule; verify `TestPoisonBatchIsDeadLetteredWithinTheRetryBudget`, `TestPoisonListingBatchIsDeadLettered`, `TestPoisonBatchDLQCarriesNoGAClientIDWithoutConsent`, `TestStoreOutageIsDeadLetteredWithinTheRetryBudgetAndReplaySends`
- [x] 1.2 Restate the timing scenarios (rebalance fit of a maximum-size batch, of engagement polls, of the GA4 relay) with the budget and `MaxPollRecords`; verify a test that computes each bound from the constants
- [x] 1.3 Spec deltas, `FEATURES.yaml`, README

## 2. team-domain

Owns: `team-domain/**` except `go.mod` and `go.sum`; `specs/domain-consumer-logging/`, `specs/seller-enforcement-hold/`, `specs/consumer-key-redaction/`, `specs/domain-go-sdk/`.

- [x] 2.1 Identity and erasure consumers take the record-consumer rule; verify the tests that today assert `store attempts = 5` assert a dead-lettered record within a short budget and at least 2 attempts
- [x] 2.2 Spec deltas, `FEATURES.yaml`, README

## 3. team-engagement and team-gateway

Owns: `team-engagement/**`, `team-gateway/**` except `go.mod` and `go.sum`; `specs/engagement-sdk-runtime/`, `specs/gateway-service-runtime/`.

- [x] 3.1 Engagement listing and identity consumers take the record-consumer rule; verify `TestFailingRecordParkedWithinTheRetryBudget`
- [x] 3.2 An unrecognised `ENV` fails at load naming `ENV`; verify `TestUnrecognisedEnvFailsAtLoad` (engagement) and `TestEnvOutsideBothSetsFailsAtLoad` (gateway)
- [x] 3.3 Spec deltas, `FEATURES.yaml`, READMEs

## 4. team-chat and team-notification

Owns: `team-chat/**`, `team-notification/**` except `go.mod` and `go.sum`; `specs/chat-service/`, `specs/notification-service-runtime/`.

- [x] 4.1 Chat identity consumer and the notification consumer take the record-consumer rule; verify a dead-letter test with a short budget in each service
- [x] 4.2 Spec deltas, `FEATURES.yaml`, READMEs

## 5. team-promotion and team-referral

Owns: `team-promotion/**`, `team-referral/**` except `go.mod` and `go.sum`; `specs/new-user-vouchers/`, `specs/promotion-service-runtime/`, `specs/referral-service/`.

- [x] 5.1 Promotion consumers (`consumeMaxAttempts` removed) and the referral consumer take the record-consumer rule; verify the DLQ tests with a short budget
- [x] 5.2 Spec deltas ("after 3 attempts" becomes the budget), `FEATURES.yaml`, READMEs (SDK version line in team-referral)

## 6. team-payment and team-verification

Owns: `team-payment/**`, `team-verification/**` except `go.mod` and `go.sum`; `specs/payment-service-runtime/`, `specs/verification-runtime/`.

- [x] 6.1 Settlement and erasure consumers (payment) and the erasure consumer (verification) take the record-consumer rule; verify `TestConsumer_TransientErrorRetriedThenDLQ`, `TestReturnRefunded_TransientErrorRetriedThenDLQ`, `TestConsumerLogsKeyFingerprintNotKey`
- [x] 6.2 Spec deltas, `FEATURES.yaml`, READMEs (SDK version line in team-verification)

## 7. team-order and team-eval

Owns: `team-order/**`, `team-eval/**` except `go.mod` and `go.sum`; `specs/order-service-runtime/`, the eval capability that states the consumer rule.

- [x] 7.1 The `payment.events` consumer and the eval consumer take the record-consumer rule; the `math.MaxInt32` consumers are unchanged; verify `TestPaymentTransientFailureParksWithinTheRetryBudget`, `TestPaymentConsumerLogsKeyFingerprintOnly`
- [x] 7.2 Check handlers that return a wrapped upstream status (`internal/order/cart.go`, `flashprice.go`, `bundle.go`, `saga.go`): an RPC test shows which code a caller gets for `NotFound` and for `PermissionDenied` from team-domain; add an `ErrorTable` rule only where a spec scenario requires another code
- [x] 7.3 Spec deltas, `FEATURES.yaml`, READMEs

## 8. team-search and team-sharing

Owns: `team-search/**`, `team-sharing/**` except `go.mod` and `go.sum`; `specs/search-bestseller-rating/`, `specs/search-service-runtime/`, `specs/sharing-service/`.

- [x] 8.1 The indexer consumers take the record-consumer rule; verify a dead-letter test with a short budget
- [x] 8.2 Spec deltas (the e2e scenarios that say "5 handler attempts" state the budget and keep the 60 s bound), `FEATURES.yaml`, READMEs (SDK version line in team-sharing)

## 9. Close (orchestrator)

Owns: `specs/deploy-runtime/`, `platform-gitops/FEATURES.yaml`.

- [x] 9.0 `deploy-runtime` restates the unrecognised-ENV scenario; the platform-gitops FEATURES entry follows

- [x] 9.1 Sequentially for the 16 services: build, vet, test, lint
- [x] 9.2 `openspec validate go-sdk-v1-1-0-bump --strict`; `ci_local.sh specs features repo proto tests-asdlc tdd`; `ci_local.sh --docker-tools security`

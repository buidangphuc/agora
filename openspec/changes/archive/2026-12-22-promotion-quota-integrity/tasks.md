Shared contract for every packet:

- Proto (`BindReservation`) and generated stubs are packet 0 (orchestrator); no packet here edits `platform-core/packages/proto` or generated files.
- Check command: `go build ./... && go vet ./... && go test ./...` in `team-promotion` through `~/.cache/agora-env/buildlock.sh` with `GO_SDK_REQUIRE_DOCKER=1`, then `make lint`.
- No comments in code diffs; never log raw user, buyer or order ids.

## 1. Voucher reservation integrity

Owns: `team-promotion/internal/voucher/**`, `team-promotion/internal/rpc/voucher.go`, `team-promotion/internal/rpc/voucher*_test.go`, `team-promotion/internal/rpc/authz_test.go`, `team-promotion/internal/store/reservation.go`, `team-promotion/internal/store/voucher.go`, `team-promotion/internal/store/voucher*_test.go`, `team-promotion/internal/store/migration_test.go`, `team-promotion/internal/store/migrations/0012_reservation_order_binding.up.sql`, `team-promotion/internal/store/migrations/0012_reservation_order_binding.down.sql`, `team-promotion/internal/store/storefake/reservation.go`, `team-promotion/internal/store/storefake/voucher.go`, `team-promotion/internal/docs/**`, `team-promotion/FEATURES.yaml`, `team-promotion/README.md`.

- [x] 1.1 Migration 0012: `order_id`, `bound_at`, partial index; verify `TestReservationOrderBindingColumns` (up, down, existing rows unbound)
- [x] 1.2 Store: conditional commit and release returning the voucher id, `used` increment in the same transaction, bind update, live-hold counts (bound or unexpired) in both stores; verify `TestConcurrentCommitIncrementsOnce`, `TestCommitReleaseRaceHasOneWinner`, `TestCommitRollsBackWhenIncrementFails`
- [x] 1.3 Service: per-voucher lock then `used + live holds < quota` at reserve; per-user count includes bound holds; `quota = 0` and no per-user limit take no lock; verify `TestQuotaRaceAtReserve`, `TestQuotaCountsLiveHolds`, `TestExpiredHoldFreesQuota`, `TestBoundHoldKeepsQuota`, `TestZeroQuotaUnlimited`, `TestBoundHoldCountsPastExpiry`, `TestPerUserLimitRace`
- [x] 1.4 Service: commit accepts a bound hold at any age and refuses an expired unbound hold; release works in both states; verify `TestCommitAcceptsBoundHoldPastExpiry`, `TestCommitRefusesExpiredUnboundHold`, `TestReleaseFreesBoundHoldQuota` (also frees the per-user count), `TestCommitIdempotentAndRelease`, `TestReleaseFreesHold`
- [x] 1.5 Service and handler: `BindReservation` with the error table of the spec, SERVICE plus `promotion.reserve` only; verify `TestBindReservationBindsLiveHold`, `TestBindReservationIdempotent`, `TestBindReservationRefusesExpiredHold`, `TestBindReservationErrors`, `TestBindReservationDoesNotNeedOrder`, `TestBindReservationCommittedSameOrder`, `TestBindReservationRequiresServicePrincipal`
- [x] 1.6 Handler and service: a user principal in its own `preview:` namespace takes a validate-only path (same checks, no row, no lock that writes); service principals keep real holds; verify `TestValidateAndReservePreviewWritesNothing`, `TestValidateAndReservePreviewEchoesScope`, `TestValidateAndReservePreviewNamespaceDenied`, `TestPreviewReportsQuotaExhausted`, `TestPreviewDoesNotCountTowardPerUserLimit`, `TestValidateAndReserveIdempotent`, `TestValidateAndReserveHandlerEchoesScope`
- [x] 1.7 `CreateVoucher` refuses negative quota, percent outside 1..100, unspecified discount type, non-positive `discount_value`, `ends_at` before or equal to `starts_at`, negative `min_spend`, before the duplicate check and the audit append; update existing `TestCreateVoucher*` fixtures; verify `TestCreateVoucherRefusesNegativeQuota`, `TestCreateVoucherPercentBounds`, `TestCreateVoucherRefusesUnspecifiedDiscountType`, `TestCreateVoucherEndsNotAfterStartsRefused`, `TestCreateVoucherRefusesNonPositiveDiscountValue`, `TestCreateVoucherRefusesNegativeMinSpend`, `TestPerUserFieldsKeepAuthz`
- [x] 1.8 `internal/docs` spec-citation test accepts the new scenario test names; README (redemption flow, quota at reserve, bind, preview, migration table row 0012, cancelled campaigns not active) and FEATURES.yaml (`promotion.buyer-previews-voucher-own-namespace`, `promotion.buyer-cannot-reserve-outside-preview` acceptance text: preview writes no hold; `promotion.voucher-checkout-completes-through-saga` unchanged) follow; verify the `internal/docs` tests

E2E track:

- [x] 1.9 platform-e2e: preview leaves no hold and does not consume a per-user limit of 1 (`security/promotion_access.feature` `A buyer previews a voucher under their own namespace`); a quota-1 voucher cannot be held by two buyers at once; the saga scenario `A voucher checkout still completes through the saga` still commits once. Depends on packet 0 and `order-fulfilment-integrity` for the bind call

## 2. Flash-sale cancelled campaigns

Owns: `team-promotion/internal/flashsale/**`, `team-promotion/internal/rpc/flashsale.go`, `team-promotion/internal/rpc/flashsale*_test.go`, `team-promotion/internal/rpc/campaign*_test.go`, `team-promotion/internal/store/flashsale.go`, `team-promotion/internal/store/flashsale_campaign.go`, `team-promotion/internal/store/flashsale*_test.go`, `team-promotion/internal/store/campaign*_test.go`, `team-promotion/internal/store/storefake/flashsale.go`, `team-promotion/internal/store/storefake/flashsale_hold.go`.

- [x] 2.1 Store active queries (`flashsale.go` active lookups and the list-active query) exclude rows with `cancelled_at` set; storefake `active()` matches; verify `TestActiveQueriesExcludeCancelled`, `TestCancelledCampaignNotActive`
- [x] 2.2 `GetActiveFlashSale` and `ListActiveCampaigns` handlers read through the filtered queries; a non-cancelled campaign on the same listing is returned; verify `TestListActiveExcludesCancelled`, `TestCancelledAndActiveSameListing`
- [x] 2.3 Holds taken before a cancel still commit and release; reserve stays `not_active`; update the cancel tests in `internal/flashsale/flashsale_cancel_test.go` that assume a cancelled campaign is still active; verify `TestCancelKeepsHoldsCommittable`, `TestCancelRacesReserve`, `TestCancelCampaignIdempotent`

E2E track:

- [x] 2.4 platform-e2e: `Cancelling an active campaign keeps held and sold units` also asserts `GetActiveFlashSale` returns `active=false` after the cancel. README and FEATURES lines for this packet are written by packet 1 (single owner of both files)

## Why

The 2026-12-17 pattern review found that voucher quota and per-user limits in team-promotion can be exceeded, and that commit/release can corrupt `used`:

- `CommitReservation` and `ReleaseReservation` (`internal/voucher/voucher.go:598-641`) read the status, then call an unconditional `UpdateStatus` (`internal/store/reservation.go:187`), then a separate `IncrementUsed` (`internal/store/voucher.go:252`). Commit racing release, or a crash between the two statements, leaves `used` and the hold status disagreeing.
- The quota check (`voucher.go:559`) reads a stale voucher row and compares `used` only. Holds that are reserved but not yet committed do not count, and only the per-user path takes an advisory lock, so N concurrent buyers all pass a quota of 1.
- A hold expires 15 minutes after creation even when its order is placed and awaiting payment, so a slow payment loses the voucher.
- A user token may call `ValidateAndReserve` in the `preview:` namespace (`internal/rpc/voucher.go:203-212`), and today that writes a real hold that counts against the per-user limit and is never released.
- A cancelled flash-sale campaign is still returned by the active-campaign queries (`internal/store/flashsale.go:125-131,146-150,218`, `internal/rpc/flashsale.go:187`, the storefake `active()`), while `flashsale_hold.go:112-125` already refuses reserving on it.
- `CreateVoucher` (`voucher.go:143-169`) validates only a blank code, `per_user_limit` and duplicates.

Decisions by the user (2026-12-18): holds live as long as the order; quota is enforced at reserve; a user preview is validate-only; commit and release are conditional transactions.

initiative: none (standalone; part of the money-and-quota PR with `payment-money-integrity` and `order-fulfilment-integrity`).

## What Changes

- Commit and release each run in one transaction with `UPDATE ... WHERE status = 'reserved'` returning the voucher id; `used` moves only when a row changed. Commit of a committed hold stays a success without a second increment.
- Quota is enforced at reserve under a per-voucher lock: `used + live holds < quota`. The per-user limit and the quota both count committed uses, live unbound holds and order-bound holds. `quota = 0` stays unlimited.
- New RPC `VoucherService.BindReservation(reservation_id, order_id) -> (bound bool)` (contract C1; proto and generated code are owned by packet 0 of the orchestrator, not by this change). Service-only, same caller rule as `CommitReservation`. A bound hold does not expire by time and counts until committed or released; an expired hold cannot be bound; unknown id is `NOT_FOUND`; idempotent.
- Commit accepts a bound hold at any age and refuses an expired unbound hold. Unbound holds keep the 15 minute TTL.
- A user principal's `ValidateAndReserve` in its own `preview:` namespace is validate-only: no row, nothing counted. Service principals keep real reservations. The team-frontend call site is unchanged.
- Active flash-sale reads (store, storefake, `GetActiveFlashSale`, `ListActiveCampaigns`) exclude cancelled campaigns.
- `CreateVoucher` refuses negative quota, percent outside 1..100, unspecified discount type, non-positive `discount_value`, `ends_at` before or equal to `starts_at` and negative `min_spend`.
- Migration `0012_reservation_order_binding`: `voucher_reservations.order_id text NOT NULL DEFAULT ''` and `bound_at timestamptz NULL`, plus a partial index on `(voucher_id)` where `status = 'reserved'` for the live-hold count. Additive; down drops them. Existing rows stay unbound.

Specs: new capability `voucher-reservation-integrity`; MODIFIED `voucher-per-user-limits`, `promotion-access-control`, `promotion-service-runtime`, `voucher-scope`; ADDED requirements in `flash-sale-admin` and `promotion-admin-vouchers`. `order-multishop-checkout` and `order-lifecycle-guards` belong to `order-fulfilment-integrity` and are not touched.

## Non-goals

- A purge job for rows left by older preview calls (there are none after this change; rows written before it remain until a follow-up).
- Anonymous ad click billing, subscription charge ordering, renewal SKIP LOCKED claim.
- Durable retry of flash-sale hold release; flash-sale holds keep their existing semantics.
- The team-order side of binding, commit and release (change `order-fulfilment-integrity`).
- A gateway route for `BindReservation` (service-to-service only).

## Impact

- Repos: `team-promotion` only (`internal/voucher`, `internal/rpc`, `internal/store`, `internal/store/storefake`, `internal/flashsale`, migration 0012, README, FEATURES.yaml). Proto and stubs: packet 0.
- Runtime: reserve on a quota-limited voucher takes a per-voucher advisory lock, so reserves of one such voucher are serialised; unlimited vouchers with no per-user limit take no lock.
- Callers: team-order must call `BindReservation` after placement, otherwise its holds still expire after 15 minutes (behaviour as today). A user preview no longer creates a hold.
- Tests pinning today's behaviour that change: `TestValidateAndReservePreviewEchoesScope`, `TestValidateAndReservePreviewNamespaceDenied` (assertions on hold existence), `TestCommitIdempotentAndRelease`, `TestReleaseFreesHold`, `TestQuotaExhaustedRejected`, cancel tests in `internal/flashsale/flashsale_cancel_test.go`, `TestCreateVoucher*` fixtures that use zero or unspecified terms.

## Non-functional requirements

- Latency: reserve p95 under 50 ms at the service with 20 concurrent reserves on one quota-limited voucher (the lock is held for one count query and one insert). Commit, release and bind: one transaction, p95 under 30 ms.
- Availability: no new dependency; a lock wait is bounded by the request deadline and fails as `UNAVAILABLE`, never as a quota overrun.
- Limits: `reservation_id` and `order_id` at most 128 characters, non-empty.
- Consistency: `used` never exceeds `quota` for `quota > 0` through reserve plus commit; `used` equals the number of committed holds of the voucher.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| `voucher_reservations.order_id` (new) | internal identifier, linkable to a buyer through team-order | order-bound hold lifetime and audit of which order holds a voucher | contract performance (checkout) | same row lifetime as the reservation; erased with the buyer's reservation data by the existing erasure flow (`promotion-user-erasure`) |
| `voucher_reservations.bound_at` (new) | timestamp | hold lifetime | contract performance | same as above |
| `buyer_id` on reservations | personal (pseudonymous id) | per-user limit | contract performance | unchanged |

No new field is logged; logs carry no raw buyer or order ids (keyed fingerprints only).

## Threat model

- Assets: voucher quota and discount budget, per-user limits, `used` counters.
- Abuse cases: a burst of concurrent reserves oversubscribes a limited voucher; a user token floods `preview:` calls to exhaust quota or per-user limit; a user token binds or commits holds; a buyer pins a hold forever by never paying (bounded because order-bound holds are released by team-order cancel and unpaid expiry; promotion does not time them out); a cancelled campaign keeps showing a sale price.
- Authorisation rule: `CommitReservation`, `ReleaseReservation` and `BindReservation` need a SERVICE principal with exact scope `promotion.reserve`; a user token, an admin token and an anonymous caller are refused. A user token may only validate inside `preview:<own id>:` and writes nothing.

## Open questions

- Replay of a `reservation_id` whose hold is released or expired-unbound keeps today's behaviour (original result, no re-check); assumed, confirm.
- The per-voucher lock is skipped when `quota = 0` and `per_user_limit = 0`; assumed.
- Rows written by preview calls before this change stay until a purge follow-up.

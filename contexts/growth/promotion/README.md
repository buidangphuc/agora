# promotion

Go gRPC service (`:50061`) for the **promotions** bounded context. It owns shop and platform
**vouchers** (with an idempotent reserve/commit/release redemption seam used by checkout),
**flash-sale campaigns** (sale price plus a stock meter), **seller subscription plans**
(`FREE`/`PRO`/`PREMIUM`, entitlements lookup), **sponsored ad slots** and the **xu account** of a user (ADR-0024). It does discount
arithmetic and quota bookkeeping only. It never moves money itself (AGENTS.md section 7): `Subscribe` and
the renewal sweeper ask `payment` `ChargeSellerFee` to debit the seller wallet; ad campaigns charge no wallet: a click only adds the bid to the campaign's `spent`. Status: deployed in the root compose.

## Contract

The contract is `contracts/platform/promotion/v1/promotion.proto` and `xu.proto`.
Callers pass identity as gRPC metadata `x-principal-id`, `x-principal-type` (`user`, `service`,
`anonymous`) and `x-principal-scopes` (comma-separated). The SDK auth interceptor (chained by `grpcx.NewServer`) only parses
these into a principal; each RPC handler in `internal/rpc` enforces its own rule. `RequirePrincipal` rejects a missing,
`anonymous` or ANONYMOUS-type principal. A staff permission (`packages/go/pkg/staffperm`) counts only for a principal of type user (`requireStaff`). The xu report needs `xu.view`; `requireSeller` (ad campaign management) needs `listing.write`.

Erasure is not an RPC: a user is erased only by the `UserErased` event on `identity.events` (see Events).

| Service / RPC | Authorization (as implemented) |
|---|---|
| `VoucherService/CreateVoucher` | Principal required. Scope `PLATFORM` (and unspecified) needs `voucher.edit`. Scope `SHOP` needs `listing.write`; `seller_id` is forced to the caller's id. `InvalidArgument` for: `per_user_limit` outside 0..1000, no `discount_type`, a `discount_value` that is not positive (or over 100 for a percent), a negative `quota`, `min_spend` or `max_discount`, `ends_at` not after `starts_at`. The code is trimmed and stored in upper case, and every lookup by code does the same. A code already in use is `AlreadyExists`. The voucher is always `VOUCHER_KIND_STANDARD` with no owner. |
| `VoucherService/GetVoucher` | None (public read by code). A user-bound voucher (`owner_user_id` set) is readable only by its owner; anyone else, anonymous included, gets `NotFound`. |
| `VoucherService/ListVouchers` | None. Filters by `seller_id` from the request (empty = platform). User-bound vouchers are never listed. |
| `VoucherService/ListMyVouchers` | Any signed-in principal, no scope; `Unauthenticated` for anonymous. The usable vouchers (active, started, not expired, not used up) bound to the caller and, after them, the ones the caller saved (`saved` true), each group soonest expiry first, at most 50 in all. |
| `VoucherService/SaveVoucher`, `UnsaveVoucher` | Any signed-in USER principal, no scope; both can be repeated. Saves a voucher without owner that is active and has not ended; it reserves no quota. A voucher of another buyer or an unknown id is `NotFound`; a stopped voucher is `FailedPrecondition` with the reason `VOUCHER_INACTIVE`, an ended one `VOUCHER_ENDED`, an own bound voucher with `VOUCHER_BOUND_TO_YOU`, the 101st save `VOUCHER_SAVE_LIMIT`. Saves of vouchers that no longer run do not count and are deleted at the next save (`internal/store/voucher_save.go`). |
| `VoucherService/DeactivateVoucher` | Staff permission `voucher.edit`. Writes a `voucher.deactivate` audit event first (fail-closed, `Unavailable` with `ErrorInfo` `promotion.platform/AUDIT_UNAVAILABLE`), then sets `active = false`; idempotent (keeps the first `deactivated_at`). An inactive voucher is refused by `ValidateAndReserve` (`internal/voucher/voucher_reserve.go:180`). |
| `VoucherService/DeleteVoucher` | Staff permission `voucher.edit`. Only a voucher that is not of a shop, has no owner and is stopped or has ended, else `FailedPrecondition` with the reason `VOUCHER_STILL_RUNNING` (it runs or is still to start) `VOUCHER_OF_SHOP` or `VOUCHER_BOUND`. Audited as `voucher.delete` (fail-closed) while the voucher row is locked and before it changes; `used` in the event is true exactly when the voucher is archived. Without a reservation row the voucher is removed and its code is free again; with one it is archived (`archived` true): it leaves `ListVouchers` and the saves, `GetVoucher` and a second delete answer `NotFound`, new reservations are refused as inactive, stored ones still answer a replay, and the code stays taken (`internal/store/voucher_delete.go`). |
| `VoucherService/UpdateVoucher` | Staff permission `voucher.edit`. Only `ends_at` (must be in the future and after `starts_at`), `quota` (positive, never lowered, not on an unlimited voucher), `per_user_limit` (0..1000) and `new_user_only` change; the last two are `InvalidArgument` on a `VOUCHER_KIND_NEW_USER` voucher, and `owner_user_id` and `kind` are server-owned; all fields are written in one UPDATE, so a refused write changes none; nothing to change is `InvalidArgument`, an inactive voucher `FailedPrecondition`. Audited as `voucher.update` (fail-closed) (`internal/voucher/voucher_lifecycle.go:184`). |
| `VoucherService/ValidateAndReserve`, `CommitReservation`, `ReleaseReservation`, `BindReservation` | `Commit`/`Release`/`Bind`: SERVICE principal holding `promotion.reserve` only (user/admin tokens are `PermissionDenied`, anonymous is `Unauthenticated`). `ValidateAndReserve` is dual-mode: a SERVICE principal with `promotion.reserve` is trusted (request `buyer_id`/`seller_id` honoured) and takes a real hold, except under a `preview:` id, which is validate-only for every caller; any other authenticated principal gets `buyer_id` forced to its own id and `reservation_id` must start `preview:<its id>:` (else `PermissionDenied`), and the call is validate-only: it returns the discount and writes no hold, so nothing counts toward quota or the per-user limit. `BindReservation(reservation_id, order_id)` makes a live hold order-bound (`bound=true`); empty or over-128-character ids are `InvalidArgument`, an unknown id is `NotFound`, a released, expired-unbound, committed-unbound or other-order-bound hold is `FailedPrecondition`, and the same order again is `bound=true`. It does not look the order up (`internal/rpc/voucher.go`, `internal/voucher/voucher_reserve.go`). |
| `FlashSaleService/ListMyCampaigns` | Requires `listing.write` (an admin scope does not replace it); lists only campaigns whose `seller_id` is the caller's id, optional status filter, paged. Campaigns with an empty `seller_id` are never listed. |
| `FlashSaleService/CancelMyCampaign` | Requires `listing.write`. Only a scheduled campaign owned by the caller can be cancelled; an unknown or foreign id is `PermissionDenied` alike, a started campaign is `FailedPrecondition`, a repeat cancel is idempotent. Not audited. |
| `VoucherService/ListMyShopVouchers` | Requires `listing.write`. Lists the caller's SHOP vouchers in every state (inactive included); user-bound and platform vouchers never appear. |
| `VoucherService/DeactivateMyShopVoucher` | Requires `listing.write`. Only a SHOP voucher owned by the caller with no `owner_user_id`; unknown or foreign id is `PermissionDenied` alike. Not audited. |
| `FlashSaleService/CreateCampaign` | Principal required plus `campaign.edit` (staff path) or `listing.write` (seller path). Callers without `campaign.edit` must own the listing: `listing` `GetListing` (as the caller) must return `seller_id` equal to the caller id. Foreign listing is `PermissionDenied`, unknown listing `InvalidArgument`, lookup failure is `Unavailable` (fails closed, `ErrorInfo` `promotion.platform/LISTING_UNAVAILABLE`). `sale_price` and `stock_cap` must be positive, `ends_at` after `starts_at` and in the future, and `sale_price` below the listing price. Callers with `campaign.edit` must send an `idempotency_key` (8-64 of `[A-Za-z0-9_-]`, kept 24 hours): a replay with the same payload returns the first campaign, a different payload is `AlreadyExists`; the staff path also looks the listing up (no owner check) (`internal/flashsale/flashsale.go`, `internal/rpc/flashsale.go`). `per_buyer_limit` (0 = no limit) must not be negative. |
| `FlashSaleService/GetActiveFlashSale`, `ListActiveCampaigns`, `GetFlashSaleStock` | None (public reads). `ListActiveCampaigns` sets `flash_sale_disabled` when the kill-switch is off. `GetActiveFlashSale` answers for the user of the call: with a `per_buyer_limit` it returns `buyer_remaining`, and `active=false` once nothing is left; a visitor gets the public limit. |
| `FlashSaleService/ListCampaigns` | Staff permission `campaign.view`. Every campaign, newest first, optional `statuses` filter (`SCHEDULED`, `ACTIVE`, `ENDED`, `CANCELLED`, derived from the window and `cancelled_at`), offset cursor; also returns `flash_sale_disabled` (`internal/flashsale/flashsale_list.go:66`). |
| `FlashSaleService/CancelCampaign` | Staff permission `campaign.edit`. Scheduled or active only (ended is `FailedPrecondition`, unknown `NotFound`); audited as `campaign.cancel` (fail-closed); sets `cancelled_at`, after which reserve refuses the campaign and `GetActiveFlashSale` and `ListActiveCampaigns` no longer return it (`internal/flashsale/flashsale_cancel.go:21`). |
| `FlashSaleService/UpdateCampaign` | Staff permission `campaign.edit`. Scheduled campaigns only (`FailedPrecondition` otherwise); same price, stock cap and window checks as create, price checked against the listing; audited as `campaign.update` (fail-closed) (`internal/flashsale/flashsale_update.go:33`). It replaces `per_buyer_limit` too. |
| `FlashSaleService/ReserveFlashSaleStock`, `CommitFlashSaleStock`, `ReleaseFlashSaleStock` | SERVICE principal holding `promotion.reserve` only (user/admin tokens are `PermissionDenied`); see [Flash stock holds](#flash-stock-holds). |
| `SubscriptionService/ListPlans` | None. |
| `SubscriptionService/Subscribe` | Requires `listing.write` (buyer-only is `PermissionDenied`); seller id is the caller's id. Empty `plan_id` is `InvalidArgument`, unknown `NotFound`. Under a per-seller lock (`internal/subscription/billing.go`): an upgrade or a new paid plan charges the full plan price (no proration) through `ChargeSellerFee` with key `sub:<id>:<period_seq+1>:<plan_id>`, then starts a `term_days` period with `auto_renew` on; a lower tier while a paid plan is active is deferred as `pending_plan_id` (no charge); the current plan resumes `auto_renew` and clears a pending downgrade (no charge); FREE without an active paid plan changes nothing. Insufficient withdrawable balance is `FailedPrecondition`, any other payment error `Unavailable`; both leave the plan and period unchanged. The attempted plan, period and amount are committed before the charge (`internal/subscription/attempt.go`). If an earlier attempt for another plan or price is open, it is checked first, also when the request itself needs no charge (current plan, lower tier, FREE): already paid means that plan starts and is returned with no new charge (a lower requested plan becomes `pending_plan_id`), so compare the returned `plan_id` with the requested one; not paid means the attempt is replaced or removed, unknown is `Unavailable`. |
| `SubscriptionService/GetMySubscription` | Requires `listing.write`; returns the caller's active subscription with `current_period_end` and `auto_renew`, or an empty response when there is none (`internal/rpc/subscription.go:74`). |
| `SubscriptionService/CancelSubscription` | Requires `listing.write`; turns `auto_renew` off and clears `pending_plan_id`, the plan stays until `current_period_end`; no active paid plan is `FailedPrecondition` (`internal/subscription/billing.go`). |
| `SubscriptionService/GetEntitlements` | Principal required. Only a `service` principal may read another seller; every other type (user, admin, unspecified) reads only its own id (fail closed). Answers `plan_limits` (allowances with `unlimited` or `count`, analytics level, priority support); the text map `limits` is never set. |
| `SponsoredService/CreateAdCampaign` | Requires `listing.write`; every caller must own the listing (same `listing` check as `CreateCampaign`, fails closed). A `bid`/`budget` above `MAX_AD_BID`/`MAX_AD_BUDGET`, a `bid` below `MIN_AD_BID` and a `budget` below the bid are `InvalidArgument`, each with its own reason and the limit as metadata; `ListMyAdCampaigns` sends `min_bid`, `max_bid` and `max_budget`. Seller id is the caller's id. |
| `SponsoredService/ListSponsoredSlots` | None (public). With `placement` `search` (needs `category_id`, else no slots) or `home` (all categories) it returns up to `limit` (default 2, max 4) `slots` of servable campaigns (active, budget left covers the bid, seller neither banned nor suspended), best bid first, oldest first on ties, one per listing, each with a single-use `impression_token`; tokens and impression counts are written in one transaction and a failed write is `Unavailable`. Unknown placement or `limit` outside 0..4 is `InvalidArgument`. `ad_placement` wins over `placement`, and an unknown value is `InvalidArgument`. Without either it keeps the legacy `listing_ids` answer, also without banned and suspended sellers. |
| `SponsoredService/ListMyAdCampaigns` | Requires `listing.write`; returns only the caller's campaigns, newest first (`created_at`, `id` descending) with a keyset cursor; `page_size` default 50, clamped to 100; a malformed cursor is `InvalidArgument` (`ListMyAdCampaigns` in `internal/sponsored/sponsored.go`). Each campaign carries `spent`, `impressions`, `clicks` and `category_id` (`internal/rpc/common.go:209`). |
| `SponsoredService/PauseAdCampaign`, `ResumeAdCampaign` | Requires `listing.write`; empty `campaign_id` is `InvalidArgument`. One conditional `UPDATE` scoped to the caller's seller id (`internal/store/sponsored.go:37`): pause moves `ACTIVE`, `PAUSED` or `PAUSED_BUDGET` to `PAUSED`; resume moves `PAUSED` to `ACTIVE` only while `budget - spent >= bid`, and an `ACTIVE` campaign is returned unchanged. Any other state (ended, `PAUSED_BUDGET` on resume, budget left below the bid) is `FailedPrecondition`; an unknown id or another seller's campaign is `NotFound`. |
| `SponsoredService/RecordAdClick` | None (public). Empty `impression_token` is `InvalidArgument`, unknown `NotFound`. Consumes the token in one transaction and charges the bid only for the first click of a signed-in user per campaign and Vietnam day; an anonymous or repeated click adds 1 to `unbilled_clicks` and is answered with `charged=false`; an expired or already clicked token, a click by the campaign's own seller, a non-active campaign or budget left below the bid is answered with `charged=false`; a charge that leaves less than one bid sets `PAUSED_BUDGET` (`internal/store/sponsored.go:270`). Store errors are `Unavailable`. |
| `XuService/CheckIn`, `GetMyXu`, `ListMyXuEntries` | A signed-in `user` principal, no scope; `Unauthenticated` for anonymous, `PermissionDenied` for a service. The user is the caller. See [Xu](#xu). |
| `XuService/GetXuBalance`, `HoldXu`, `BindXu`, `ReleaseXu`, `ReturnXu` | SERVICE principal holding `promotion.reserve` only; not routed at the gateway. See [Xu of a checkout](#xu-of-a-checkout). |
| `XuService/GetXuLiability` | A user with `xu.view`. Sums over all users: live xu, live xu that expire within 30 days, xu held by open checkouts, and of the last 30 days the xu earned by source, spent, returned and expired. Not audited. |

Also served: `grpc.health.v1.Health` (service `""` follows the `postgres` check, service `liveness` does not) and gRPC reflection (`GRPC_REFLECTION_ENABLED`, default false, only allowed when `ENV` is `local` or `test`).

**Consumes:** `payment` `PaymentService/ChargeSellerFee` (service principal `service-promotion`, scope `payment:write`, `UPSTREAM_PAYMENT_ADDR`) for plan charges and renewals. `order` `OrderService/HasCompletedOrder` (service principal `service-promotion`, scope `order.read`, `UPSTREAM_ORDER_ADDR`) for `new_user_only` vouchers; any error, timeout or refusal is `Unavailable` (fail closed). Kafka `identity.events` (`UserRegistered`) and `referral.events` (`ReferralAttributed`, `ReferralRejected`) issue one `VOUCHER_KIND_NEW_USER` voucher per account (see [New-user vouchers](#new-user-vouchers)). `listing` `ListingService/GetListing`, called with the
caller's forwarded principal (plus scope `listing.read`), to verify ownership and price in `CreateCampaign`, price in `UpdateCampaign` and ownership in `CreateAdCampaign` (`UPSTREAM_LISTING_ADDR`).
It also reads the principal metadata and depends on Postgres, Kafka and Flipt (below). In the root compose, `order`, `listing` and `gateway` set
`UPSTREAM_PROMOTION_ADDR=promotion:50061`.

Redemption flow: `ValidateAndReserve` is idempotent on `reservation_id` (a retry returns the
original hold; a released hold returns `valid=false`). It validates the time window, `min_spend`,
quota and, for shop vouchers, that the voucher `seller_id` equals the request `seller_id`, then stores
the discount. Quota is enforced at reserve: for `quota > 0` the hold insert runs in one transaction under
a per-voucher advisory lock and is refused with `VOUCHER_REFUSAL_QUOTA_EXHAUSTED` when `used` plus the live holds
is at least `quota` (live = `reserved` and either order-bound or unexpired); `quota = 0` is unlimited and
takes no quota lock. `BindReservation` makes a hold order-bound: it stops expiring by time and counts
toward quota and the per-user limit until committed or released. `CommitReservation` and
`ReleaseReservation` are each one transaction. `vouchers.used` rises by 1 only when a commit changed a
row (a repeat commit is `committed=true` with no second increment, commit of a released or unknown hold is
`false`, commit accepts a bound hold at any age and refuses an unbound hold past `expires_at`). A release
locks the hold and frees it whether it was reserved or committed; a committed hold also lowers `used` by 1,
which the database keeps at 0 or more. A release does not read the end date or the state of the voucher, so
a voucher that comes back keeps its own end date and may be of no use. A repeat release is `released=true`
and changes nothing, an unknown id is `released=false`. Discount: percent =
`subtotal*value/100` capped by `max_discount` (when > 0); fixed = `value`; always clamped to
`[0, subtotal]`.

Retention: a daily job (also at start) deletes released holds and expired unbound holds older than 30 days (`PurgeReleasedAndExpired`, `internal/store/reservation.go`); committed and order-bound holds are kept.

A voucher code is 3 to 32 letters A-Z or digits, trimmed and upper-cased first; the table has the same CHECK, and the status columns keep only the statuses of the Go lists (`migrations/promotion/0006_code_format_and_status_checks.up.sql`).

Each refusal that a user can hit has its own `ErrorInfo` reason (`internal/rpc/common.go`, `contracts/testdata/refusal-reasons.json`). Reasons with metadata: `VOUCHER_CODE_INVALID` (`min_length`, `max_length`), `VOUCHER_PER_USER_LIMIT_INVALID` and `VOUCHER_PERCENT_ABOVE_MAX` (`max`), `VOUCHER_QUOTA_BELOW_CURRENT` (`quota`, `used`), `VOUCHER_SAVE_LIMIT` (`limit`), `FLASH_SALE_PRICE_NOT_BELOW_LISTING` (`listing_price`), `AD_BID_TOO_LOW` (`min_bid`), `AD_BID_TOO_HIGH` (`max_bid`), `AD_BUDGET_TOO_HIGH` (`max_budget`), `AD_BUDGET_BELOW_BID` (`bid`), `AD_BUDGET_SPENT` (`budget`, `spent`, `bid`), `SUBSCRIPTION_BALANCE_SHORT` (`price`). A flash sale with a `variant_id` that the listing does not have is refused with `FLASH_SALE_VARIANT_UNKNOWN`.

Per-user rules: after the idempotent-replay check, `ValidateAndReserve` refuses with `valid=false` and refusal `VOUCHER_REFUSAL_NOT_ELIGIBLE` when the voucher has an owner other than the buyer, or when `new_user_only` is set and the buyer has a completed order; and with `VOUCHER_REFUSAL_PER_USER_LIMIT` when `per_user_limit > 0` and the buyer already has that many committed or unexpired reserved holds. The per-user count, the quota check and the hold insert share one transaction under the per-voucher advisory lock, so concurrent reserves are serialised (vouchers with `quota = 0` and `per_user_limit = 0` take no advisory lock). Every insert of a hold also locks the voucher row (`FOR KEY SHARE`), which `DeleteVoucher` takes `FOR UPDATE`, so a deletion and a hold cannot miss each other. The per-user check runs before the quota check. An unbound hold expires `VOUCHER_RESERVATION_TTL` after it is created (`voucher_reservations.expires_at`) and then stops counting; committed and order-bound holds always count. An unavailable `HasCompletedOrder` is gRPC `UNAVAILABLE`; no hold is made.

Renewal: the renewal sweeper (`internal/consumer/renewal.go`, every minute, 500 rows per pass) takes active subscriptions whose `current_period_end` has passed and whose seller is not under an unexpired suspension, under the same per-seller lock. The account status is read under that lock before the charge is prepared and again before it is sent: a banned seller is not charged and the row becomes `cancelled` (a fee that was already booked still starts its term), a suspended one is left unchanged until the suspension ends, and the retry window does not end it. `auto_renew` off sets the row `cancelled` (FREE). Otherwise it charges the pending plan (or the current one) once per period with key `sub:<id>:<period_seq+1>:<plan_id>` and starts a new term; insufficient balance sets the row `expired` (FREE) at once, other payment errors are retried until `SUBSCRIPTION_RENEWAL_RETRY_WINDOW` after `current_period_end` and then expire it. An open charge attempt that differs from the wanted renewal is checked first, as in `Subscribe`: a paid one starts its term and keeps `auto_renew`, an unpaid one is replaced; a lapse on a payment error keeps the attempt so the next `Subscribe` can resume it. Gauge `subscription_renewals_overdue` counts rows still due after a pass; rows of suspended sellers are neither listed nor counted.

## New-user vouchers

`internal/consumer` consumes `identity.events` and `referral.events` (groups `promotion.identity` and `promotion.referral`, DLQ topics `identity.events.promotion.dlq` and `referral.events.promotion.dlq`; a record that keeps failing is retried for 25 s then dead-lettered, one record per poll, and a malformed event is a permanent failure dead-lettered after one attempt). Each account gets at most one `VOUCHER_KIND_NEW_USER` voucher: a fixed, platform-scoped, single-quota, `per_user_limit` 1 voucher bound to the account, valid for `NEW_USER_VOUCHER_TTL` from issue. `UserRegistered` without a referral code issues the welcome voucher (`NEW_USER_WELCOME_AMOUNT`). With a code it waits for the referral verdict: `ReferralAttributed` issues the invited voucher (`NEW_USER_INVITED_AMOUNT`), `ReferralRejected` issues the welcome voucher, and a verdict that arrives before the registration is kept and used. If no verdict arrives within `NEW_USER_VERDICT_TIMEOUT` the sweeper (every `NEW_USER_VERDICT_SWEEP_INTERVAL`) issues the welcome voucher; a later verdict changes nothing. Processed event ids (`promotion_processed_events`) make redelivery a no-op; issued bookkeeping older than 30 days is purged daily. NEW_USER vouchers emit no `VoucherChanged`, and logs carry only fingerprints.

A refusal is a value of `VoucherRefusal` (`contracts/platform/promotion/v1/voucher_refusal.proto`) in `ValidateAndReserveResponse.refusal`; the old text field `reason` is never set. A reserve without a `reservation_id` is `INVALID_ARGUMENT`.

`ValidateAndReserveResponse.scope` and `seller_id` echo the voucher's scope and owning seller on the valid, rejected and idempotent-replay paths. `scope` is `VOUCHER_SCOPE_SHOP` with `seller_id` set for shop vouchers, and the stored scope (`VOUCHER_SCOPE_PLATFORM`, or unspecified if it was created without one) with an empty `seller_id` for platform vouchers. Both are empty (unspecified scope, empty `seller_id`) when the code matches no voucher, or when a replayed `reservation_id` has no stored voucher.

## Xu

Every amount of xu is a lot in `xu_lots` with its own `expires_at`: 23:59:59 in Vietnam on the same calendar day 12 months after it was
earned (28 February for 29 February). The balance is the sum of `remaining` over the lots with `expires_at` in the future; it is not
stored. `xu_entries` is the append-only history, and per user the sum of its amounts equals the sum of `remaining` over all lots.

- `store.BookXu` is the only way to earn: it checks the erasure mark, locks the account row and writes lot and entry in one transaction.
  A pair of kind and source is booked once.
- `CheckIn` earns `XU_CHECKIN_AMOUNT` once per user and Vietnam day. A second call of the day earns 0. The streak goes back to 1 after a missed day.
- `ReferralRewardReleased` on `referral.events` (group `promotion.referral`) earns `amount_xu` for `referrer_id`, source `reward_id`, day `released_at`.
  A record without one of them, or with an amount of 0 or less, goes to the DLQ. The reward of an erased user is skipped.
- The sweep (`PostgresXuRepository.Expire`, hourly and at start) empties expired lots and writes one `EXPIRE` entry per lot. Reads do not wait for it.
- Lock order: erasure lock, account row, hold, lot.

### Xu of a checkout

`order` holds xu before the orders exist (`internal/store/xu_hold.go`). `HoldXu` takes the shares of a checkout from the live lots, the
earliest expiry first, and writes one hold and one `SPEND` entry per order, all or none (`XU_SHORT`). A replay of the `checkout_id` takes
nothing more; other shares are `AlreadyExists`.

- A hold is `HELD` for 15 minutes. `BindXu` makes all holds of the checkout `BOUND`; a bound hold ends only by a release. A sweep each
  minute returns ended holds. `BindXu` of an ended hold is `XU_HOLD_ENDED`.
- `ReleaseXu` returns the rest of a checkout or of one order and closes the hold. A repeat and an unknown id answer 0.
- A return fills the lots the xu came from, the latest expiry first, with their old date. Xu of a lot that expired meanwhile come back in
  one `RETURN` lot of 30 days; xu of an expired `RETURN` lot are not renewed, and the history shows the return and the expiry.
- Metrics: `promotion.xu_booked{kind}` counts every booked entry as a positive amount, `promotion.xu_stale_holds` the holds of open checkouts older
  than 30 minutes. Neither carries an id.
- `order` calls `ReturnXu` for the xu of every undo. `store.Return` books each refund key once and never more than the hold still has, so a release and a
  refund of one order pay once. An order without a hold is refused; a hold of an erased buyer books nothing.
- The erasure empties `user_id` in the holds and deletes their lots. A later release returns 0 and creates no account.
- Closed holds are kept.

## Layout

ADR-0016 layout under `internal/`:

| Package | Role |
|---|---|
| `internal/app` | wiring: `grpcx.NewServer`, `rpc.Register`, consumers and purge jobs, the subcommand `backfill-campaign-sellers` |
| `internal/config` | settings (SDK `config.Load`) |
| `internal/store` | Postgres stores |
| `internal/upstream` | `audit`, `listing`, `order` and `payment` clients |
| `internal/consumer` | new-user voucher issuance from identity and referral events, xu of released referral rewards and of refunds, verdict sweeper, purge, subscription renewal sweeper |
| `internal/listing` | listing ownership check |
| `internal/voucher` | voucher rules and discount arithmetic |
| `internal/flashsale` | flash-sale campaigns and stock holds |
| `internal/subscription` | plans, entitlements, subscribe/cancel billing |
| `internal/sponsored` | sponsored ad campaigns |
| `internal/rpc` | gRPC handlers and authorization |

## Events

Produces no domain event. Consumes `identity.events` for `UserErased` and `shop.events` for the status of shops; the erasure is event-driven only
and the voucher API has no erasure RPC.

| Consumed topic | Type (`EventEnvelope.type`) | Group / DLQ | Effect |
|---|---|---|---|
| `identity.events` | `platform.identity.v1.UserStatusChanged` | `promotion.account-status` / `identity.events.promotion-status.dlq` | Read from the beginning of the topic. Stores status, end and `changed_at` per user in `promotion_account_status` under the seller lock of the renewal; an event that is not newer changes nothing, an erased user stores nothing, and an event without a user id or `changed_at` goes to the DLQ. A banned or suspended (end not reached) seller gets no renewal charge and no ad slot. |
| `shop.events` | `platform.shop.v1.ShopChanged`, `platform.shop.v1.ShopErased` | `promotion.shop` / `shop.events.promotion.dlq` | Read from the beginning of the topic. Stores shop id, owner id, status and version in `promotion_shop_status` under the user lock of the owner; a version that is not newer changes nothing, an erased owner stores nothing, `ShopErased` deletes the row, and an incomplete event goes to the DLQ. A seller with a closed or suspended shop gets no ad slot; the campaign does not change. |
| `identity.events` | `platform.identity.v1.UserErased` | `promotion.erasure` / `identity.events.promotion.dlq` | In one transaction: sets `active = false` and `deactivated_at` (first value kept) on every voucher whose `owner_user_id` or `seller_id` is the user, sets `cancelled_at` on every flash sale of the user that has not ended, deletes the user's `promotion_account_status` and `promotion_shop_status` rows, `new_user_voucher_state` row and `voucher_saves`, ends the user's seller subscription (plan FREE, status `cancelled`, `auto_renew` false, no pending plan; no refund, so the renewal sweep never charges it again) and sets every ACTIVE, PAUSED or PAUSED_BUDGET ad campaign of the user to ENDED (counters kept, unspent budget dropped). Reservations, flash sale holds and other users' rows are untouched; redelivery and a user without data are no-ops; a malformed event (undecodable, bad payload, empty `user_id`) goes to the DLQ. |

The erasure also remembers the user in `promotion_erased_users`, in the same transaction and under a lock per user that
`UserRegistered`, the referral verdicts and the xu bookings share. It deletes the xu account with its lots and entries. A `UserRegistered`, `ReferralAttributed` or `ReferralRejected` of a remembered user stores nothing
and issues no voucher: it is logged without the user (`event of an erased user skipped`) and its offset is committed.
`CreateVoucher`, `SaveVoucher`, `ValidateAndReserve` (for its buyer), `CreateCampaign`, `Subscribe`, `CreateAdCampaign` and `XuService/CheckIn` take the same lock and store nothing
for a remembered user, whose access token can still be valid: they answer `NotFound` (`user not found`, as identity does).

## Data

Own database `promotion_db` (role `promotion_app`, which reads and writes rows only). The migration
`0001_initial` in `contexts/growth/migrations/promotion/` (golang-migrate, `.up.sql`/`.down.sql`) creates the schema and the subscription plans:

| Table | Notes |
|---|---|
| `vouchers` | unique `code` (CHECK: trimmed upper case); `active` (default true), `deactivated_at`; `owner_user_id`, `kind`, `per_user_limit`, `new_user_only`; one new-user voucher (`kind` 2) per owner; `archived_at` set when a used voucher was deleted |
| `voucher_saves` | one row per user and saved voucher; deleted with the voucher, when it is archived, and when the user is erased |
| `voucher_reservations` | unique `reservation_id`; `expires_at`; `order_id` (default `''`) and `bound_at` once bound to an order; partial index `voucher_reservations_live_idx` on the `reserved` holds of a voucher |
| `new_user_voucher_state` | one row per registered user: `has_code`, `verdict`, `issued_at`; the referral code itself is not stored |
| `flash_sale_campaigns` | `cancelled_at`; `seller_id` (default `''`, unassigned) with a partial index `per_buyer_limit` (default 0, never negative). |
| `flash_sale_holds` | Flash-sale stock holds, primary key `reservation_id` (`reserve`, `commit`, `release`; see Flash stock holds) `buyer_id` (default `''`) with a partial index on campaign and buyer; the erasure empties it. |
| `campaign_idempotency` | PK `actor_id`, `key`; payload hash, campaign id |
| `subscription_plans` | seeded `plan_free` (0), `plan_pro` (199000), `plan_premium` (499000); `term_days` (default 30, CHECK > 0); `limits` JSONB with typed allowances (CHECK); `0005` dropped `features` |
| `seller_subscriptions` | unique `seller_id`; period, `auto_renew`, `pending_plan_id`, `period_seq`; nullable `attempt_plan_id`, `attempt_period_seq`, `attempt_amount`: the plan charge sent but not yet settled |
| `ad_campaigns` | `spent`, `impressions`, `clicks` (paid), `unbilled_clicks` (free), `category_id`; indexes for bid order and serving |
| `ad_impressions` | PK `token`; `campaign_id`, `listing_id`, `expires_at` (30 minutes after issue), `clicked_at`; the verdict sweeper purges rows older than 30 days |
| `ad_click_days` | who already cost a bid: PK `campaign_id`, `day` (Vietnam), `clicker_key` (SHA-256 of campaign id and user id, personal data); the verdict sweeper purges rows more than 2 days old |
| `promotion_processed_events` | consumer dedupe ledger |
| `promotion_account_status` | PK `user_id`; `status`, `until`, `changed_at` of the account (personal data); deleted when the user is erased |
| `promotion_shop_status` | migration `0003_shop_status`; PK `shop_id`; `owner_id`, `status`, `version` of a shop (tied to a person through the owner id); deleted by `ShopErased` and when the owner is erased |
| `promotion_erased_users` | erased users: `user_hmac` (primary key, hex HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`; no clear id), `erased_at`; never purged |
| `xu_accounts` | PK `user_id`; `streak`, `last_checkin` (Vietnam day); the lock row of every xu write |
| `xu_lots` | `kind` (`CHECK_IN`, `REFERRAL`, `RETURN`) and `source_id` unique together; `amount`, `remaining` (0..`amount`), `earned_at`, `expires_at`; deleted with the account |
| `xu_holds` | PK `order_id`; `checkout_id`, `user_id` (empty after an erasure), `amount`, `returned`, `state` (`HELD`, `BOUND`, `CLOSED`), `expires_at` |
| `xu_hold_lots` | which lot gave how much to a hold, and how much of it returned |
| `xu_returns` | PK `order_id`, `refund_key`; `amount` asked and `returned`; makes a refund give its xu back once |
| `xu_entries` | `kind` and `ref` unique together; `amount` is negative when xu leave; deleted with the account |

The service holds no migration and never migrates. The image `agora-growth-migrations`
(`infra/docker/migrations.Dockerfile`, argument `promotion`) applies the SQL as the role `promotion_owner`; the
`promotion-migrate` one-shot container in the root compose runs it. It needs only `DATABASE_URL` and exits non-zero on
failure or a dirty state.

## Configuration

Read in `internal/config/config.go` through the SDK `config.Load` (struct tags are the source of truth).
Startup fails when a required key is missing or invalid.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | none | required |
| `LOG_LEVEL` | `info` | |
| `LOG_JSON` | `true` | JSON vs text slog |
| `GRPC_HOST` | `0.0.0.0` | |
| `GRPC_PORT` | none | required (`.env.example`, compose and the chart set `50061`) |
| `GRPC_REFLECTION_ENABLED` | `false` | refused unless `ENV` is `local` or `test` |
| `SHUTDOWN_GRACE` | `10s` | graceful stop deadline |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | delay before stopping after readiness fails |
| `DATABASE_URL` | none | required |
| `DB_MAX_CONNS` | `10` | pgx pool size |
| `OTEL_ENABLED` | `false` | |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `""` | |
| `OTEL_SERVICE_NAME` | `promotion` | |
| `FLIPT_ADDR` | `localhost:9000` | Flipt gRPC endpoint |
| `FEATURE_FLAGS_EVAL_TIMEOUT` | `500ms` | |
| `KAFKA_BROKERS` | `localhost:9092` | comma-separated; required in staging and prod |
| `UPSTREAM_LISTING_ADDR` (subcommand `backfill-campaign-sellers`) | none | `server backfill-campaign-sellers` with `ENV`, `DATABASE_URL` and `UPSTREAM_LISTING_ADDR` (all required) sets `seller_id` on campaigns where it is empty from `GetListing(listing_id).seller_id`, in keyset batches of 100. Idempotent, never overwrites; a deleted listing stays unassigned; a lookup failure stops the run (finished batches stay). Runs with the login of the service, `promotion_app`. Run once per environment after the migrations |
| `UPSTREAM_AUDIT_ADDR` | none | required. `audit` gRPC address (`audit:50066` in compose). Platform/unspecified-scope `CreateVoucher` (`voucher.platform_create`), `SHOP` `CreateVoucher` by a `voucher.edit` caller (`voucher.admin_create`), `DeactivateVoucher`, `UpdateVoucher`, `DeleteVoucher`, admin `CreateCampaign`, `CancelCampaign` and `UpdateCampaign` write an audit event (as `service-promotion`, `audit.write`) before inserting; an audit failure is `Unavailable` and nothing is created. Seller paths are not audited |
| `MAX_AD_BID` | `1000000` | Upper bound on a sponsored ad bid; larger is `InvalidArgument` |
| `MAX_AD_BUDGET` | `1000000000` | Upper bound on an ad campaign budget; larger is `InvalidArgument` |
| `MIN_AD_BID` | `500` | Lower bound on a sponsored ad bid (must be >= 1); a lower bid, or a budget below the bid, is `InvalidArgument` |
| `UPSTREAM_LISTING_ADDR` | none | required. `listing` gRPC address (`listing:50051` in compose) |
| `UPSTREAM_ORDER_ADDR` | none | `order` gRPC address (`order:50055` in compose). Unset does not stop boot; `new_user_only` checks then fail closed with `Unavailable` |
| `UPSTREAM_ORDER_TIMEOUT` | `500ms` | per-call bound for `HasCompletedOrder` |
| `UPSTREAM_PAYMENT_ADDR` | none | required. `payment` gRPC address (`payment:50056` in compose). `SubscriptionService/Subscribe` and the renewal sweeper charge the seller wallet through `PaymentService/ChargeSellerFee` (service principal `service-promotion`, scope `payment:write`, key `sub:<id>:<period_seq+1>:<plan_id>`), and ask whether an earlier key is booked by sending an amount no wallet can hold (`AlreadyExists` booked, `FailedPrecondition` free); a blank value stops boot |
| `UPSTREAM_PAYMENT_TIMEOUT` | `2s` | per-call bound for `ChargeSellerFee`, must be > 0; a timeout is `Unavailable` and changes nothing |
| `SUBSCRIPTION_RENEWAL_RETRY_WINDOW` | `1h` | how long after `current_period_end` a transient renewal charge error is retried before the seller lapses to FREE, must be > 0 |
| `NEW_USER_WELCOME_AMOUNT` | `20000` | welcome voucher discount, must be > 0 |
| `NEW_USER_INVITED_AMOUNT` | `30000` | invited voucher discount, must be > 0 |
| `NEW_USER_MIN_SPEND` | `100000` | minimum subtotal of new-user vouchers, >= 0 |
| `NEW_USER_VOUCHER_TTL` | `336h` | validity of an issued new-user voucher, must be > 0 |
| `NEW_USER_VERDICT_TIMEOUT` | `30m` | wait for a referral verdict before issuing the welcome voucher |
| `NEW_USER_VERDICT_SWEEP_INTERVAL` | `1m` | sweeper period |
| `XU_CHECKIN_AMOUNT` | `200` | xu per daily check-in, must be > 0 |
| `ERASURE_TOMBSTONE_SECRET` | local value for local/test | Required when ENV is staging or prod, never empty. Key of the HMAC under which erased users are remembered (`promotion_erased_users`). After a change the users erased before are no longer recognised. |
| `VOUCHER_RESERVATION_TTL` | `15m` | lifetime of an unbound reserved hold for quota and per-user counting; an order-bound hold does not expire |

The only flag is `flash-sale-enabled` (fail-open, default true). Switched off, it makes
`GetActiveFlashSale` and `ListActiveCampaigns` return nothing and `ReserveFlashSaleStock` refuse new holds with `not_active`; `ListActiveCampaigns` and `ListCampaigns` report it in `flash_sale_disabled`.

## Run locally

Root compose (from the repo root; it also starts Postgres and Redpanda; add `flipt` for flag evaluation):

```bash
docker compose up --build promotion
```

This runs `promotion-migrate` first, then the server on `:50061` with `DATABASE_URL` pointing
at the shared `postgres:5432`. There is no `--profile jobs` component.

Standalone, from the repository root:

```bash
cp contexts/growth/promotion/.env.example contexts/growth/promotion/.env     # DATABASE_URL points at localhost:5438; the compose Postgres is on localhost:5432
make proto   # writes packages/go/gen; once, and after a proto change
go run ./packages/go/cmd/migrate contexts/growth/migrations/promotion   # with DATABASE_URL of the login promotion_migrator
make run UNIT=contexts/growth/promotion                 # go run ./cmd/server
```

Smoke test (grpcurl; set `GRPC_REFLECTION_ENABLED=true` locally):

```bash
grpcurl -plaintext -d '{"code":"SUMMER2026"}' localhost:50061 platform.promotion.v1.VoucherService/GetVoucher
grpcurl -plaintext -H 'x-principal-id: seller1' -H 'x-principal-type: user' -H 'x-principal-scopes: listing.write' \
  -d '{"code":"SHOP10","scope":"VOUCHER_SCOPE_SHOP","discount_type":"DISCOUNT_TYPE_PERCENT","discount_value":10}' \
  localhost:50061 platform.promotion.v1.VoucherService/CreateVoucher
grpcurl -plaintext localhost:50061 grpc.health.v1.Health/Check
```

## Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make check UNIT=contexts/growth/promotion` | merge gate: `go vet ./...`, golangci-lint with the SDK config, race tests with `GO_SDK_REQUIRE_DOCKER=1`, the `.env.example` check |
| `make test UNIT=contexts/growth/promotion` | `go test -race ./...` |

Database tests run against Docker Postgres and never skip; a skip is a gate failure. This repo has no hosted CI; `make check UNIT=contexts/growth/promotion` is the gate to run before merging.

## Spec and verification

- `FEATURES.yaml` declares 661 features: 15 `automated` (each with a `covered_by` scenario, for example in
  `e2e/tests/e2e/features/promo/` and `security/promotion_access.feature`) and 646 `not-testable` (`grep -c '^  - id:'` and `grep -c 'status: <s>'` on `FEATURES.yaml`).
- Verify coverage with `make -C e2e features-check` and, per change,
  `make -C e2e spec-check CHANGE=<id>`.
- Behaviour changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- `GRPC_PORT` has no code default and the image sets none; compose and the chart set `50061`.

## Flash stock holds

`FlashSaleService` exposes `ReserveFlashSaleStock`, `CommitFlashSaleStock` and
`ReleaseFlashSaleStock` for the order saga. They are service-only: the caller must be a
`service` principal with the `promotion.reserve` scope (users, even with the scope, are
`PERMISSION_DENIED`).

- A cancelled campaign is not active: `GetActiveFlashSale` returns `active=false` for it, `ListActiveCampaigns` omits it, and a non-cancelled campaign on the same listing is still returned. Holds taken before the cancel still commit and release.
- Reserve holds units under a lock on the campaign row; a hold expires 15 minutes after reserve.
  It is idempotent on `reservation_id` and refuses with `not_active`, `price_changed`, `buyer_limit` or
  `insufficient_stock` (checked in that order), in `refusal` and, as text, in `reason`. A cancelled campaign, a listing or variant that does not match
  and the `flash-sale-enabled` switch being off also give `not_active`.
- A campaign with a `per_buyer_limit` counts the committed units and live holds of `buyer_id` over every order and
  variant, under the same lock. An empty `buyer_id` is then `INVALID_ARGUMENT`. Holds from before `0010` have no buyer
  and count for nobody. A reserve for an erased user is refused.
- Commit adds the held quantity to `stock_sold` (idempotent; refused once released or expired).
- Release returns the units, also after commit (it then decrements `stock_sold` once).
- `GetFlashSaleStock` reports `remaining = stock_cap - stock_sold - active holds`, floored at 0.
- The RPC layer logs the text of an unexpected error, so an error of the store never holds a user id or a voucher code.
- Released and expired holds older than 30 days are purged daily; committed holds are kept.

## Known gaps

- **`ListVouchers` and `GetVoucher` are public**, including by arbitrary `seller_id`.
- The `flash-sale-enabled` kill-switch gates the public reads and new stock holds; it does not block `CreateCampaign`.

## Links

- Rules: [`../../../AGENTS.md`](../../../AGENTS.md); root ASDLC: [`../../../README.md`](../../../README.md)
- ADRs in `docs/adr/`: 0001 proto distribution, 0002 async broker, 0003 auth model,
  0004 observability, 0008 inventory reservation model (mirrored by the reservation pattern),
  0010 service zero-trust

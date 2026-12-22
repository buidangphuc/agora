## Why

The 2026-12-17 pattern review found defects in the listing write path and its read-side consumers, re-verified against the current code on 2026-12-18:

- A seller's title or price edit writes back the stock number the edit form loaded. `updateListing` (`team-domain/internal/store/listing_pg.go`) sets `stock = $10` and deletes and re-inserts every variant with the client's stock. Reserve and release never touch `updated_at`, and the guard value is the server's own read, so a stale form silently restores sold units (oversell) and a variant sent without an id gets a new id that no cart or active reservation knows.
- `ReserveStock` refuses only `held` listings; a draft, pending, rejected or banned listing can be reserved by any caller that skips the checkout precheck.
- `CreateListing` keeps a client-supplied id and checks neither title nor price; a price of 0 or below flows into the cart total.
- `GetImageUploadUrl` signs only `host`: any extension and any content type can be PUT to the public bucket for 15 minutes.
- `GetShipmentTracking` (`team-order/internal/rpc/order.go`) has no principal or owner check; the `order-service-runtime` spec lists it as an anonymous exception, so the spec changes with the code.
- team-search keeps `saved_searches` after `UserErased`, accepts an unbounded cursor `from` (OpenSearch rejects it as `Internal`), and retries an undecodable event for the whole retry budget.
- team-notification never updates its last-seen stock from stock events, so "5 -> sold out by orders -> seller restocks" fires no back-in-stock alert; `ListNotifications.total_unread` counts all rows; notification and alert ids are 8 hex characters of a UUID (primary key, collisions roll back a whole fan-out).

Decisions by the user (2026-12-18, not reopened here): D4, stock leaves `UpdateListing` and a restock is a signed delta applied atomically, variants follow the same rule, proto change plus the seller form; D5, stock events caused by orders only update the last-seen level and the back-in-stock alert fires only when a seller edit takes stock from 0 to positive. The other items follow the defaults listed under "Defaults chosen".

initiative: review-fixes-2026-12 (no `plans/` folder; decisions in the coordinator scratchpad)

## What Changes

### Proto shape (packet 0, additive, `buf breaking` stays green)

`platform.listing.v1`:

```
message UpdateListingRequest {
  Listing listing = 1;
  int32 stock_delta = 2;
  repeated VariantStockDelta variant_stock_deltas = 3;
}
message VariantStockDelta {
  string variant_id = 1;
  int32 delta = 2;
}
```

- `stock_delta` is the only way an update changes the stock of the base listing; `0` (the default) means no change. `VariantStockDelta.delta` is the same for one existing variant; a zero delta is a no-op.
- `Listing.stock` and `Variant.stock` on an `UpdateListingRequest` are read for no existing row any more: they are ignored. `Variant.stock` is the initial stock only of a variant without an id (a new variant). On `CreateListingRequest` `Listing.stock` and `Variant.stock` keep meaning "initial stock".
- Each delta is applied in the update's transaction as one conditional statement (`stock = stock + delta WHERE stock + delta >= 0`, computed in 64 bits). A delta that would leave stock below zero fails the whole update with `FAILED_PRECONDITION` and nothing is written. Because reserve already subtracts held units from `stock`, "below zero" is also "below the units held by active reservations": a seller can never withdraw units a checkout holds. A result above `2147483647` is `INVALID_ARGUMENT`.
- Doc comments of `UpdateListing`, `Listing.stock`, `Variant.stock` and `GetImageUploadUrl` are updated. `GetImageUploadUrlRequest` gets no field.

### team-domain

- `UpdateListing`: base stock written only by `stock_delta`; variants upserted by id (name, sku, price, image updated, stock untouched), a variant without id inserted with its initial stock, `variant_stock_deltas` applied per variant; a variant absent from the request is removed only when it has no active reservation (`FAILED_PRECONDITION` otherwise); a variant id that is not the listing's is `INVALID_ARGUMENT`. The removal check locks the variant rows (`SELECT ... FOR UPDATE`) so a concurrent reserve cannot slip in. The admin path (`listing.admin_update`, audited first) follows the same rules and the audit event records `stock_delta`. No migration.
- `ReserveStockIdempotent`: allowed only when the listing's status is `published`; the status read takes a row lock (`FOR SHARE`) held until the reservation commits, so a concurrent ban or unpublish is ordered with it; a retry of an existing reservation id stays a no-op.
- `CreateListing` ignores a client-supplied id (always a new uuid); `CreateListing` and `UpdateListing` validate title (trimmed, 1-200 characters), price (1 to 1,000,000,000,000), stock and variant stock (>= 0), variant price (>= 0, 0 keeps meaning "use listing price"); a violation is `INVALID_ARGUMENT` and nothing is written.
- `GetImageUploadUrl`: content type must be one of `image/jpeg`, `image/png`, `image/webp`, `image/gif` (`INVALID_ARGUMENT` otherwise); the object key extension is derived from the content type and the client filename extension is ignored; `content-type` joins the signed headers so storage refuses a PUT with another content type.

### team-order (one RPC)

`GetShipmentTracking` requires a principal (`auth.RequirePrincipal`, `UNAUTHENTICATED` otherwise), loads the order of the shipment and applies `canViewOrder` (buyer, seller, admin, or service with `order.read`); anyone else gets `PERMISSION_DENIED`. Lookup by tracking code, shipment id and order id is kept. `order-service-runtime` drops the anonymous exception for this RPC.

### team-search

- A new consumer on `identity.events` (own group, DLQ `identity.events.search.dlq`) runs in the indexer binary and deletes the erased user's `saved_searches` rows (idempotent delete, no dedupe table, no migration). The indexer binary therefore also loads Postgres settings.
- `decodePage` rejects a cursor whose `from + size` exceeds 10,000 with `INVALID_ARGUMENT` (`SearchListings` and `ListSavedSearches`); hybrid deep paging below the cap keeps reporting lexical.
- An undecodable payload, or a stock/sales/rating event with an empty listing id, is wrapped in `consume.Permanent` (straight to the DLQ, no retry budget). A negative `stock` or a missing `occurred_at` stays retried-then-parked.

### team-notification

- `handleStockChanged` updates `listing_last_seen` stock (for any listing, known or not) and never fires back-in-stock; the alert fires only in `handleListingChanged`, as today. Low-stock behaviour is unchanged.
- `ListNotifications.total_unread` counts `is_read = false` rows only.
- Notification ids and alert subscription ids are `noti_<uuid>` and `alert_<uuid>` with the full 36-character UUID.

### team-frontend-seller

The edit form shows current stock read-only and offers a signed "adjust stock" field (and one per existing variant); it sends `stockDelta` and `variantStockDeltas` only when non-zero and never sends absolute stock on update. New listings and new variant rows keep an absolute initial stock field. The upload call already sends the file's content type as `Content-Type`, so no change is needed there.

### Callers of `UpdateListing` that set stock (found by search of the repo)

No production service other than the seller UI calls `UpdateListing` (the gateway forwards it unchanged; `team-gateway/internal/edge/listing.go` needs no code change). There are no SQL or script seeds that call it. The callers that set stock are all in `platform-e2e` (packet 6): `tests/e2e/support/oic_order_support.py` `set_listing_stock`; `step_definitions/in_stock_recommendations_steps.py` `_sell_out`; `step_definitions/srm_stock_steps.py` `seller_edits_stock`; `step_definitions/notification_alert_steps.py` `_update_listing(stock=...)` and `seller_restocks`; `src/api/services/listing_service.py` `update_listing(stock=...)`, reached from `step_definitions/journey_steps.py` `seller_updates_price_and_inventory` and `step_definitions/d2_seller_steps.py` `seller_with_low_stock`. The admin path is exercised by `test_listing_admin_audit.py` (it sends status, not a stock change; unchanged). Every other e2e caller reads a listing and writes it back with one non-stock change; the echoed stock is now ignored, so they need no change.

## Non-goals

- S3d (a suspended seller publishing inside the 60 s window): accepted by `seller-enforcement-hold` as specified.
- Wall-clock `occurred_at` as the read-model version, and a sweep that retries `vector_pending` / `tags_pending`: both are new design (a per-listing sequence, a backfill requirement), not defects of the current spec.
- S5 (team-eval erasure drop): its behaviour is pinned by the open change `eval-labeling-service` scenario EO-14.
- Listing alerts ignoring notification preferences: mandated by `notification-service-runtime`.
- An upload size limit: it needs a new `size_bytes` field on `GetImageUploadUrlRequest` and a matching change in every uploader; not decided. Per-variant sold-out detection for back-in-stock (the event carries base stock only).
- Proto edits are made only by packet 0; no other packet touches proto or generated files.

## Impact

- Repos: `platform-core` (proto), `team-domain`, `team-order` (one handler), `team-search`, `team-notification`, `team-frontend-seller`, `platform-e2e`, derived artefacts of the proto (consumer `team-*/proto` copies, `fe-platform` generated client, three vendored tarballs, lockfiles, one changeset).
- Existing tests that change: `team-order/internal/rpc` `TestOrderHandler_Shipment` (it calls the handler with `context.Background()`; it now carries the buyer principal); team-domain tests that update a listing's stock through `UpdateListing` or rely on a client-chosen id; `TestGetImageUploadUrl_Success`; `team-notification` `TestBackInStock_FiresOnlyOnZeroToPositive` and `TestRestockDetectedAfterRestart` keep their meaning and gain stock-event variants.
- Deploy order: proto and stubs, then team-domain (an old seller form that still sends absolute stock is accepted and its stock value ignored, so a restock from an old form silently does nothing until the new form ships), then team-frontend-seller, then team-order, team-search and team-notification in any order. team-search needs `DATABASE_URL` and the identity topic in the indexer deployment before the new indexer starts.
- `team-order` packet 2 edits `internal/rpc/order.go`, which `order-fulfilment-integrity` packet 1 also edits: it runs after that packet merges.

## Non-functional requirements

- Latency: `UpdateListing` p95 not worse than today by more than 10 ms (one conditional statement per delta, one variant lock query); `ReserveStock` adds one row lock on the listing row it already reads; `GetShipmentTracking` adds one order read.
- Availability: no migration, no lock beyond the row locks above; a delta refusal rolls back the update, so no partial write.
- Limits: title 200 characters; price at most 1e12; stock results at most 2147483647; list cursor `from + size` at most 10,000; image upload URL valid 900 s.
- Consistency: a stock delta, the variant changes and the `ListingChanged` outbox row commit in one transaction; stock is changed by deltas and reservations only, so concurrent sales and restocks both survive.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| Stock, price, variant fields | Commercial, not personal | Catalogue | Contract performance | With the listing |
| `stock_delta` in the admin audit event | Operational | Trace an admin stock edit | Legitimate interest (audit) | Audit retention, no personal data |
| `saved_searches.query`, `filters` | Personal (search intent keyed by user id) | Re-run a saved search | Consent (the user saves it) | Until the user deletes it or is erased: deleted on `UserErased` (new) |
| Shipment `checkpoints.location`, `description` | May reveal the recipient's place | Delivery tracking | Contract performance | With the order; readable only by the order's parties (changed) |
| Notification rows and ids | Personal (keyed by user id) | In-app notices | Contract performance | Unchanged; erased on `UserErased` as today |

Logs carry listing ids and counts only; never a raw user id or search text.

## Threat model

- Assets: stock integrity, catalogue prices, public image bucket, shipment data, saved searches.
- Abuse: replaying a stale form to restore sold stock (oversell); reserving a listing that moderation took down; a client id or negative price injected at create; uploading an HTML or SVG file into the public bucket; reading any order's shipment by guessing an id or a tracking code; deep paging to force `Internal` errors; an erased user's search history surviving.
- Authz: stock and variant edits only by the listing owner or an admin (audited first) with `listing.write`; non-owner `PERMISSION_DENIED`; held or banned listings stay write-locked; `GetShipmentTracking` only for the order's buyer, seller, admin or a service with `order.read`; `ReserveStock` stays service-only; erasure consumption only through `identity.events`.

## Defaults chosen

| Fork | Choice | Why |
|---|---|---|
| Shape of the explicit stock change | Plain `int32 stock_delta` plus repeated `VariantStockDelta`; 0 is "no change", there is no absolute set | A delta of 0 is a no-op, so no `optional` or field mask is needed; additive and the simplest to keep atomic |
| Delta that goes below zero (also below reserved units) | `FAILED_PRECONDITION`, whole update rolled back | Same code `ReserveStock` uses for insufficient stock; reserved units are already out of `stock` |
| Delta overflow | `INVALID_ARGUMENT` | Not a state conflict |
| Stock field on update for existing rows | Ignored, no error | Old clients keep working; matches "supplied status is ignored" in `listing-status-ownership` |
| Variant update | Upsert by id; absent variant removed unless it has an active reservation | Keeps ids valid for carts and reservations; refusing removal stops a release becoming a silent no-op |
| Admin stock edit | Same delta rules; audit event gains `stock_delta` | Admin path was unguarded and unaudited for stock |
| Create id | Client id ignored (new uuid), not rejected | The listing-id comment in the proto already says "server-assigned"; listed default |
| Bounds | Title 1-200 trimmed, price 1..1e12, stock and variant price >= 0, same on update | FE already requires title and price > 0; 1e12 keeps cart sums inside int64 |
| Reserve statuses | Allow-list `published` only; status read under `FOR SHARE` | Closes banned/rejected/draft/pending and the ban race; retries of an existing id stay no-ops |
| Upload | Allow-list jpeg, png, webp, gif; extension from content type; sign `content-type`; no size cap | Follows `kyc-documents` signing; a size cap needs a proto field (open question) |
| Tracking | `PERMISSION_DENIED` for a non-owner; `INVALID_ARGUMENT` for an empty request checked first | Same as `GetOrder` |
| Search erasure | Delete rows; consumer in the indexer binary with Postgres; group `team-search-erasure`, DLQ `identity.events.search.dlq`, env `IDENTITY_EVENTS_TOPIC`; no dedupe table | Same shape as team-notification; delete is idempotent |
| Search cap | `from + size <= 10000` else `INVALID_ARGUMENT` (not an empty page) | OpenSearch default window; an explicit error beats a silent empty page |
| `consume.Permanent` scope | Undecodable payload and empty listing id only; negative stock and missing `occurred_at` stay retried-then-parked | The decision names decode errors; keeps `TestIndexerParksMalformedStockEvent` |
| Stock events and last-seen | Set for any listing, including one never seen by `ListingChanged` | The baseline is needed to fire on a later restock; first-seen `ListingChanged` still fires nothing |
| Ids | `noti_` and `alert_` prefixes kept, full UUID | Column is `VARCHAR(64)`; 41 characters fit |
| Seller form | Stock read-only on edit plus signed adjust field | Only way to express the delta without a stale absolute value |

## Open questions

- An upload size bound needs `size_bytes` on `GetImageUploadUrlRequest` (the `kyc-documents` pattern) and every uploader to send it; not in this change.
- The 10,000 cap, the 1e12 price ceiling and the 200-character title are defaults; confirm the values.
- A seller edit of variant stock never fires back-in-stock (the alert follows base stock only), as today.

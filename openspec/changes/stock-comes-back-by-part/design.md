## Context

`L` = `contexts/catalog/listing/internal`. The messages are in the design of `return-lines-contract`. Read on `main` at `d87e2b595`.

Today a reservation is active, committed or released. `ReleaseReservation` (`L/store/listing_reservation_pg.go`) moves it to released and restores the whole stored quantity. The nightly comparison of `order` demands that the reservation of a live order is committed with the quantity of the order, so a return may change neither.

## Migration `0006_reservation_returns`

```sql
CREATE TABLE reservation_returns (
    reservation_id TEXT        NOT NULL REFERENCES reservations (reservation_id) ON DELETE CASCADE,
    return_key     TEXT        NOT NULL,
    quantity       INT         NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (reservation_id, return_key),
    CONSTRAINT reservation_returns_quantity_check CHECK (quantity > 0),
    CONSTRAINT reservation_returns_key_check CHECK (return_key <> '')
);
```

Down: `DROP TABLE reservation_returns;`. The primary key serves both reads: by reservation, and by reservation and key. That the sum stays at or below the reservation is a rule over several rows; it is checked under the lock of the reservation.

## `ReturnStock` (`L/rpc/listing_stock.go`, `L/listing/listing.go`, `L/store/listing_reservation_pg.go`)

```go
type ReturnedUnits struct {
	ReservationID string
	Quantity      int32
}
func (r *PostgresListingRepository) ReturnStock(ctx context.Context, key string, items []ReturnedUnits) error
```

`auth.RequireService(ctx, "listing.write")` first, then the shape of the request: `INVALID_ARGUMENT` for an empty key or one above 200 bytes, no item, more than 200, an empty or repeated reservation, a quantity below 1. Then one transaction:

1. `SELECT reservation_id, listing_id, variant_id, quantity, status FROM reservations WHERE reservation_id = ANY($1) ORDER BY reservation_id FOR UPDATE`. One is missing: `NOT_FOUND`.
2. `SELECT reservation_id, quantity FROM reservation_returns WHERE reservation_id = ANY($1) AND return_key = $2`. All items are there with the same quantities: commit and answer OK, no event. Any other match: `FAILED_PRECONDITION`.
3. Each reservation is `committed`, else `FAILED_PRECONDITION`.
4. `SELECT reservation_id, sum(quantity) ... GROUP BY reservation_id`; sum + quantity above the reservation: `FAILED_PRECONDITION`.
5. Insert the rows.
6. `lockListings` for the distinct listings, in id order as today, then `incrementStock` for each item. `ErrNotFound` and `ErrVariantNotFound` are no failure: the row stays, no stock changes.
7. `emitStockChanges` for the listings whose stock changed: one `ListingStockChanged` per listing.

- **Lock order:** reservations in id order, then listings in id order. Reserve, release and sweep take one reservation first and the listings after it, so no cycle is possible.
- **Status of the listing:** it is not read. A hidden, banned or held listing gets its units and keeps its status, as with a release.
- **After a repeat with a part of the items** nothing is written: the key stands for the whole call.

## What else changes

| Place | Change |
|---|---|
| `ReleaseReservation` | after its UPDATE has the lock of the row, a second statement of the same transaction reads `COALESCE(sum(quantity), 0) FROM reservation_returns WHERE reservation_id = $1`, and it restores the quantity less that sum; 0 restores nothing and writes no event. The sum must not stand in the UPDATE itself: a statement that waited for the lock checks its own row again but reads other tables as they were when it began, so it would miss units that came back meanwhile. No caller reaches it today, because a return needs a delivery and a cancel excludes one. The rule stays in the service that owns the stock |
| the sweep | unchanged; it reads active reservations only, and units come back only from committed ones |
| `applyListingStockDelta`, `applyVariantStockDelta` (`L/store/listing_write_pg.go`) | the sum of reserved units leaves out what came back; those units are in the stock already |
| `ReservationStates`, `BatchGetReservations` | `returned_quantity` by a LEFT JOIN on the grouped returns of the asked ids |
| `L/store/storetest/listing.go` | the same rules in memory, under its one lock, with its rollback |
| README | the table of the stock calls and the life of a reservation |

Errors: `ErrReturnKeyTaken`, `ErrReturnAboveReservation`, `ErrReservationNotCommitted`, each `FAILED_PRECONDITION` with a fixed message and no reason code: no person reads them. Logged at WARN with the key and the reservation id.

## Races

| Race | What decides |
|---|---|
| The same key twice at once | the lock of the reservation rows; the second finds the rows of step 2 |
| Two keys for the last unit | the same lock; the second fails in step 4 |
| `ReturnStock` against `ReleaseStock` of one reservation | the same lock; after the release it is not committed, before it the release reads the sum after it has the lock and restores the rest |
| `ReturnStock` against a seller's edit | the row of the listing; both are differences |
| `ReturnStock` against the delete of the listing | the row of the listing; afterwards the units are recorded and no stock changes |

## Decisions

- A table beside the reservation and not a lower `quantity` or the status released: the comparison of live orders and the repeat of `ReserveStock` both need the number that was sold.
- All or nothing: `order` marks one undo as done, so a half answer would need a mark per line.
- The answer does not say whether the stock rose. A deleted product takes no units, `order` has nothing more to do for it, and its texts say that the units are recorded and not that they are on sale.
- No event about the cause. Every reader works from the absolute stock.

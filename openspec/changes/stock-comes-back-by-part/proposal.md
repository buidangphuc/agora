## Why

`listing` can only give back a whole reservation, and only once. When one of three sold units comes back, there is no call for it, so the unit stays off sale until the seller edits his stock by hand (finding 9 of `plans/money-flows/plan.md`).

initiative: money-flows

## What Changes

- `ReturnStock` puts a part of a committed reservation back on sale, once per key, for all named reservations or for none.
- The table `reservation_returns` holds what came back. The reservation keeps its status and its quantity.
- A release of a reservation gives back only what has not come back before.
- `BatchGetReservations` answers how many units came back.
- The room that a restock has to leave for reserved units no longer counts those that are back.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inventory-reservations`: units of a committed reservation can come back in parts; the release and the events follow.
- `listing-stock-edits`: the room for reserved units.
- `stock-reconciliation`: the read of reservations names the returned units.
- `domain-go-sdk`: who may call `ReturnStock`.

## Impact

`contexts/catalog/listing`, migration `0006_reservation_returns` of `listing_db`. `search`, `notification` and `analytics` (its history of stock) read the same event `ListingStockChanged` as today and need no change.

## Non-goals

- Calling it (`returns-name-their-lines`), and who decides how many units come back (the seller, in `order`).
- Flash sale holds of `promotion`, a cause in the stock event, a notice to buyers who wait for the product.
- Choosing a variant for a unit that was sold before its listing got variants. It goes back to the base stock, as a cancelled one does today.

## Non-functional requirements

- One call is one transaction. It locks at most 200 reservations and their listings by key, and no statement reads a table as a whole.
- No deadlock between parallel returns, releases, sweeps and edits; the property test runs them together.

## Data classification

No personal data: ids of reservations, listings and undos, and quantities. `return_key` holds an id of `order` and no id of a person.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Stock of a seller | Elevation of privilege: a seller or a buyer raises stock through the call | Only a service principal with `listing.write`; a seller with that scope is refused, and the gateway does not route it |
| Stock of a seller | Tampering: a repeat or two calls at once put a unit on sale twice | The key is unique per reservation, and the sum is checked under the lock of the reservation row |

## Rollout and rollback

Released before `order` calls it. Without a caller it does nothing. Rollback: the older version ignores the table; the down migration drops it.

## Why

`order` and `listing` share a reservation id, but nothing checks that both still agree. A lost release keeps stock away from buyers, and a reservation that was released under a live order sells one unit twice.

## What Changes

- `order` compares the reservations of its orders with `listing` every night, with the job of `money-reconciliation`.
- `listing` answers `BatchGetReservations` for it.
- `server reconcile -from <day> -to <day>` in `order`, the same gauges and alerts, and two more sections in the runbook.

## Capabilities

### New Capabilities
- `stock-reconciliation`: the two rules and the read call.

### Modified Capabilities

None.

## Impact

`contracts/platform/listing/v1`, `listing` (one read RPC), `order` (migration `0009_reconciliation`), `docs/runbooks`.

## Non-goals

- Comparing the stock number of a listing with its history. A seller can set it at any time.
- Stock of a returned order: a return gives no stock back today.

## Decisions

- The rules look at orders, not at checkouts: a reservation without an order is released by its expiry.
- The read uses the scope `listing.write` of the other stock calls, so `order` needs no new grant.
- A reservation that `listing` does not know is a difference for a live order only. For a cancelled order it holds nothing.

## Non-functional requirements

- Performance: 200 reservations per call.
- Availability: a run that cannot reach `listing` changes no item.
- Compatibility: additive contract.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `reconciliation_items.subject_id`, `ours`, `theirs` | `order_db` | internal: ids of orders and reservations with quantities, no user id | find a difference | kept, closed items stay as history |

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Reservations of all shops | Information disclosure | service principal with `listing.write` only, no gateway route |

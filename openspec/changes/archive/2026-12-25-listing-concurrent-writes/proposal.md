## Why

- An admin `UpdateListing` wrote back the status that it had read before the audit call. A ban or a seller hold committed in between was lost, and the listing was on sale again.
- A release or a TTL sweep of a variant reservation took no lock on the listing. Its event could carry the base stock from before a concurrent base reserve with a later `occurred_at`, so search kept a wrong stock until the next change.
- The sweep locked listings in the order of the reservations and could deadlock with a seller hold, which locks them by id.

## What Changes

- The admin path of `UpdateListing` writes only if the listing's status and `updated_at` are unchanged since the load, as the seller path does. Otherwise it answers `FAILED_PRECONDITION`.
- Release and sweep lock the rows of the affected listings, in id order, before they change stock.

## Capabilities

### Modified Capabilities
- `listing-moderation`, `inventory-reservations`

## Impact

`contexts/catalog/listing` only. No contract, data, event or configuration change.

## Non-goals

- `DeleteListing` stays unconditional.
- The audit event of a refused admin update stays, as for any update that fails after its audit.

## Non-functional requirements

- One more indexed statement per release and per sweep. Releases of different variants of one listing now run one after the other.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- An admin edit can no longer undo a moderation decision or a seller suspension by accident or by timing.
- Scopes and audit are unchanged.

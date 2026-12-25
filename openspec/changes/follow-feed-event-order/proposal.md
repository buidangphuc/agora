## Why

A replay of an old `PUBLISHED` event puts a deleted listing back into the follow feed, because the deletion leaves nothing behind that says when it happened.

## What Changes

- The new table `seller_listing_events` holds the time of the last applied event of every listing.
- An upsert or a removal that is older than the stored time changes nothing.
- An event without a time is no longer stamped with the current time. It counts only while no time is stored.

## Capabilities

### Modified Capabilities
- `engagement-sdk-runtime`: the order of events in the follow feed.

## Impact

`contexts/community/engagement` (migration `0005_seller_listing_events`). No contract, event or setting changes.

## Decisions

- The time of every listing is stored, not only of deleted ones. It costs the same and also stops an old hold from hiding a live listing.
- No purge, because it would open the gap again for a replay from the start.
- No backfill: there is no real data, and the first event of a listing fills its row.
- `ListingStatusChanged` is handled as it is today, with its time. Package D5 removes the case.

## Non-goals

- The clocks of the replicas of `listing`. Two clocks can reorder events that are milliseconds apart.

## Non-functional requirements

- Storage: one row of a listing id and a time per listing.
- Performance: one more statement by primary key per event.

## Data classification

A listing id and a time. No user id.

## Threat model

- Tampering: only the consumer of `listing.events` writes the table. A replay can no longer show a listing that its seller deleted or that an admin took down.

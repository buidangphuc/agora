## Why

`listing-replay` finishes a partition only when it sees the record right before the end offset. When that offset holds a
transaction marker or a record that compaction removed, no such record comes and the job waits for ever. It holds the DuckDB
lock, so the live consumer cannot start again.

## What Changes

- After 20 s without a record the job asks the broker for the offsets again. An error fails the job. An answer ends it with
  exit 0 and one WARN per unfinished partition, with the last offset seen and the end offset.
- The 20 s count only while the group has assigned all unfinished partitions. After a crashed run the broker can keep the old
  member for its session timeout, and a clock from the start would report success with nothing read. A partition that is not
  assigned for 2 minutes fails the job, and so does a lost group session.
- A record behind the captured end offset also finishes its partition.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `item-attributes`: the replay command always ends.

## Impact

`contexts/analytics/analytics/internal/app` and the command table of the README. No setting, schema or proto change.

## Non-goals

A separate rule for transaction markers: transactions and compaction are both not set up on `listing.events`, and one rule
covers every kind of gap.

## Non-functional requirements

- A topic without a gap at its end takes no longer than before.
- A gap adds about 20 s to a one-off job.

## Data classification

No new field and no new store. The WARN holds the topic, a partition number and two offsets, no listing or seller id.

## Threat model

- Asset: the `listing_sellers` rows that the replay backfills.
- Abuse: none new. The job has no caller and no new input.
- Residual risk: a broker that answers offset requests but is too slow to deliver a record in 20 s looks like a quiet topic.
  The WARN shows it, and a second run is harmless: the group commits nothing and the upsert is idempotent.

## Rollout and rollback

Nothing to migrate. A rollback is a revert.

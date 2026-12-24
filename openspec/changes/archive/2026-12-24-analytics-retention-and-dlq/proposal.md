## Why

The owner accepted 13 months as the life of a raw tracking event, but no code deletes one: `tracking_events` and
`ga4_sessions` grow for ever, and so does the Parquet export made from them.

An erased buyer can come back into the GA4 relay. Tracking events and `UserErased` are read by different consumers, so a
consented event that is read after the erasure writes the client id mapping again.

An undecodable tracking, order or listing record is logged and lost. Nobody can look at it or send it again.

The buyer app and the gateway read the consent cookie differently: for a repeated key the app takes the last value, the
gateway refuses the cookie. And after a withdrawal the last `user_id` stays in the browser's data layer.

## What Changes

- The analytics consumer deletes tracking events and GA4 sessions older than `TRACKING_RETENTION_MONTHS` (13), at start and
  once a day. The export follows, because it rewrites whole files.
- The GA4 relay keeps a keyed tombstone of each erased user and never writes a mapping for one. The cluster gives the relay
  its `ERASURE_TOMBSTONE_SECRET` from Vault, and the seed keeps the value.
- An undecodable record on `analytics.events`, `order.events` or `listing.events` goes to the dead-letter topic of its
  consumer, and the rest of its batch is stored.
- For that, a batch handler of the Go SDK can return `consume.PartialError`, which names the records to dead-letter.
- The browser consent parser refuses a repeated key and a part without `=`, as the gateway does. One table of cookie values
  tests both.
- A withdrawal pushes `user_id: null` once when an id was pushed before.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `tracking`: tracking events are deleted after 13 months.
- `ga4-export-import`: the imported sessions follow the same period.
- `ga4-purchase-relay`: no mapping for an erased buyer.
- `analytics-warehouse-erasure`: the relay's own tombstone table and its secret.
- `analytics-service-runtime`: undecodable tracking, order and listing records are dead-lettered.
- `go-platform-sdk`: `consume.PartialError`.
- `consent`: repeated keys and parts without a value.
- `ga4-destination`: a withdrawal clears the pushed id.

## Impact

- `contexts/analytics/analytics`, `packages/go/pkg/consume`, `packages/web/analytics`, `apps/buyer`, one test in
  `edge/gateway`, and the GA4 relay manifest and Vault seed in `infra/gitops`.
- No proto change. DuckDB gains the table `ga4_relay_erased` in the relay's file, created at start.
- `listing-replay` still logs and skips an undecodable record: the live consumer has sent it to the dead-letter topic.

## Non-goals

The BigQuery warehouse driver, which the next change removes. A purge of `order_facts` and `engagement_facts`. An instant
stop of the relay on withdrawal: it reacts to the next denied event. Redaction of a record that cannot be decoded at all.

## Non-functional requirements

- The purge is two DELETE statements in one transaction, once a day, in the process that owns the DuckDB file.
- A dead-letter write that fails holds the offsets of its batch. Rows already written are skipped by `event_id` when the
  batch comes again, so there are no duplicates.
- A broker outage does not send the good records of a batch to the dead-letter topic.
- Mapping writes and erasures of the relay take turns in one process. Each is one short local transaction.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `tracking_events`, all columns | analytics DuckDB, Parquet export | personal, behavioural | reports, recommendations with consent | 13 months (was: no end) |
| `ga4_sessions` | analytics DuckDB, Parquet export | pseudonymous | channel attribution | 13 months (was: no end) |
| `ga4_relay_erased.user_hmac` | DuckDB of the relay | pseudonymous, keyed | refuse late events of an erased user | kept, as `erased_users` |
| Copy of an undecodable record | `analytics.events.dlq`, `listing.events.analytics.dlq` | may be personal | inspection and redrive | 7 days, by the topic |

## Threat model

- Asset: the behaviour of a buyer who was erased or withdrew consent.
- Abuse: a late or replayed tracking event brings an erased buyer back into the relay. The write checks the tombstone under
  the same lock as the erasure.
- Abuse: somebody with the relay's file looks for a known user. The tombstone is an HMAC with a secret from Vault.
- Abuse: a corrupt record is produced to copy personal data to a second topic. The redacting producer drops a tracking
  payload it cannot decode; a value that is not an envelope is copied as it is, for 7 days, on a topic with the same readers.
- Abuse: a buyer edits the cookie so that the app sees consent and the gateway does not. Both now refuse the same values.
- Residual risk: a purchase paid shortly after a withdrawal can still be sent, until the relay reads the next denied event.

## Rollout and rollback

The first start deletes what is older than 13 months; that cannot be undone. A rollback is a revert: the table of the relay
stays unused. Users erased before this change have no tombstone in the relay; there is no real data yet.

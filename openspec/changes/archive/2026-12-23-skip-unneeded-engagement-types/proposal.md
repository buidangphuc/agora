## Why

`engagement.events` also carries `ListingRatingChanged` (read by search) and `DisputeResolved` (read by order). The
analytics engagement consumer treats every type it has no fact for as a poison record, so each review and each resolved
dispute puts a healthy record on `engagement.events.analytics.dlq` with two warnings. A real fault is hard to see there.

## What Changes

- The engagement consumer acknowledges a well-formed envelope whose type has no engagement fact, as its other consumers
  and the consumers of the other services do.
- An undecodable envelope or payload, or an envelope without an event id, is still dead-lettered.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `analytics-service-runtime`: an engagement type without a fact is skipped, not dead-lettered.

## Impact

`contexts/analytics/analytics`: `internal/events`. No proto change, migration or configuration. Rollback is a code revert.

## Non-goals

Dead-lettering undecodable tracking and listing records; storing ratings or disputes in the warehouse.

## Non-functional requirements

- A skipped record costs one envelope decode and one debug log line; it is committed with the poll.

## Data classification

No new data. Fewer copies of engagement records are kept on the dead-letter topic.

## Threat model

No new input, caller or permission. A producer that sends an unknown type is no longer visible on the dead-letter topic,
only at debug level, which is how every other consumer behaves.

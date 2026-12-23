## Why

When a Kafka broker is unreachable at the moment a consumer commits, `consume.Consumer.Run` returns the commit error. `Run` is
a lifecycle component, so `lifecycle.Run` then stops the whole service, its gRPC server included. A dead-letter write during the
same outage does the same. A short broker restart therefore takes down every service that consumes events.

## What Changes

- An offset commit or a dead-letter write that fails with a transient broker error is retried with backoff until it succeeds or
  the context ends. Errors that no retry can fix still end `Run`.
- An offset commit for a topic that does not exist is retried for 20 s and then dropped, so a deleted topic does not block the
  other topics of the consumer.
- An attempt that fails after the tenth is logged at ERROR.
- `Consumer.Check` and `BatchConsumer.Check` report the outage in the shape of `healthx.Check`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `go-platform-sdk`: consumers outlast a broker outage; a DLQ failure ends `Run` only when it is not transient.
- `engagement-sdk-runtime`, `consumer-key-redaction`, `domain-consumer-logging`: the scenarios in which a failed DLQ produce ends the
  consumer are limited to an error that is not a transient broker error. Their tests already use such an error.

## Impact

- `platform-core/packages/go-sdk/pkg/consume`, the SDK `README.md` and `CHANGELOG.md` ("Unreleased").
- `platform-core/FEATURES.yaml`: not-testable entries that name the tests.
- Services get the fix when they build against the SDK source of the root module. No tag is cut for it.
- The outbox relayer needs no change: `Run` never returns on a publish or database error, and transient errors never park a row.

## Non-goals

Registering `Check` in a service, changing the one-shot `Redrive`, and consumers that poll the client directly.

## Non-functional requirements

- Availability: a broker outage of any length does not stop a service. Work resumes at most `MaxBackoff` (default 30 s) after
  the broker is back.
- Delivery: at-least-once, unchanged. Offsets are never committed before handling.
- Operability: each failed attempt logs one record with the operation, attempt and delay, at WARN up to the tenth and at ERROR after it. The rate is bounded by the backoff.

## Data classification

No new data is collected or stored. Log records carry the record key only as a fingerprint, as before.

## Threat model

- Denial of service: a partition blocks while its write is retried. It was blocked before too, by a restarting service. The
  retry is paced by backoff, so it does not flood a recovering broker.
- Information disclosure through logs and `Check`: dead-letter errors are scrubbed of record keys before they are logged or
  returned.
- Hidden failure: a consumer that waits instead of exiting could go unnoticed. The log record per attempt, at ERROR after the tenth, and `Check` make it visible.

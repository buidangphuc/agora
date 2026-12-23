## Why

The outage fix of the SDK consumers left four gaps in how a consumer process starts, reports and stops:

- Closing a consumer client ignores the shutdown context. A client that is joining its group, or whose broker hangs, holds the
  stop for seconds or without a limit. Only referral had a bounded close, as a local copy.
- A service reports ready before its first dependency check has run. The gateway corrected this locally.
- referral gives its calls less than `SHUTDOWN_GRACE`: the database pool closes while a call is still served.
- A process that only consumes reports ready while Kafka is down, and the search indexer has no health service at all.

## What Changes

- `kafkax.Closer(client)` closes a consumer client within the shutdown context, or 10 s. Every service uses it.
- `healthx` starts NOT_SERVING and turns SERVING when the first probe has passed; `liveness` is SERVING from the start.
- referral adds the time of its workers and closers to `SHUTDOWN_GRACE`, like the other services.
- The GA4 relay, the search indexer, and the analytics consumer when it serves no query RPC, register the `Check` of their
  consumers. The indexer gets a gRPC health service; `GRPC_PORT` is now required for it.
- Tests prove for payment and verification that a broker which stops between handling and commit does not end the service.

The analytics consumer on DuckDB also answers the dashboards of the gateway, so its readiness still ignores Kafka: with the
check, a Kafka outage would take those reads down as well.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `go-platform-sdk`: first probe, bounded close of consumer clients.
- `referral-service`: a running call keeps the whole grace.
- `analytics-service-runtime`, `search-service-runtime`: Kafka in the readiness of pure consumers. The search settings text also
  states that the indexer requires `DATABASE_URL`, as the code does since the erasure consumer.
- `deploy-runtime`: the indexer is probed over gRPC.
- `payment-service-runtime`, `verification-runtime`: the service outlives a broker outage.

## Impact

- `packages/go/pkg/{healthx,kafkax,testkit}`, the composition roots of every service with a consumer, `edge/gateway`.
- `docker-compose.services.yaml` and `platform-gitops/platform/search-indexer/indexer.yaml` set `GRPC_PORT` for the indexer.

## Non-goals

Kafka in the readiness of services that answer requests, the shutdown split of verification, and the producers' close.

## Non-functional requirements

- Availability: a pod gets traffic only after its dependencies have answered once, one probe later than before.
- Shutdown: closing the consumer clients takes at most the closer part of the grace (2 s in most services).
- Delivery: at-least-once, unchanged. A client that is cut off stays in its group until the session timeout, and its uncommitted
  records are redelivered.

## Data classification

No new data is collected or stored. Health answers carry only a status; check failures log the check name.

## Threat model

- Denial of service: `liveness` never follows Kafka, so an outage does not restart pods in a loop.
- Information disclosure: the indexer opens one port that serves only the health service. No Service object points at it.
- Hidden failure: a consumer that waits for Kafka is now visible as not ready.

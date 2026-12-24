# ADR-0002 — Async broker

**Status:** Accepted; amended 2026-12-23 (Kafka only) and 2026-12-24 (outbox relay built) · **Date:** 2026-08-30

## Context

Some flows are async: event-driven read-models (search indexing), cross-service
notifications, outbox relay, and background jobs. The platform needs shared broker
infra.

The first version of this ADR ran two brokers: Kafka for events and RabbitMQ for work
queues. No service ever got a RabbitMQ client. Every asynchronous flow that was built is
an event with consumer groups, retries and a dead-letter topic, or scheduled work.

## Decision

Run **one broker, Kafka**:

- **Kafka — event streaming.** State-change events between services (a listing was
  created/updated → a search read-model reindexes). Replayable log, consumer groups,
  many independent consumers, event-carried state. **Local runtime = Redpanda**
  (Kafka-API compatible, no JVM/ZooKeeper); prod can be Apache Kafka — same client.
- **No work queue.** Scheduled work is a batch job (compose profile locally, CronJob in
  the cluster) or a ticker inside the owning service. Work caused by a state change is
  done by a consumer of that event, with retries and a dead-letter topic.
- Adding a second broker or a task store needs a new ADR that names the flow Kafka
  cannot serve.

### Conventions

- **Event topics:** `<domain>.events` (e.g. `listing.events`). **Message key =
  aggregate id** (listing id) so per-entity ordering holds within a partition.
- **Envelope:** every event is a `platform.events.v1.EventEnvelope` — `type`
  (fully-qualified proto name), `payload` (serialized domain message), plus
  `principal` (ADR-0003) and `traceparent` / `request_id` (ADR-0004) for authz +
  correlation across the async hop. Proto-first, so buf breaking-checks apply.
- **Consumers are idempotent** (upsert/delete by id) so a topic can be replayed to
  rebuild a read-model from scratch.
- **Producing an event** is done from the write path today (directly after the DB
  write). Production hardening = **transactional outbox** (team-ai already ships an
  `outbox/` store; the relay process is future work) so the event and the DB commit
  can't diverge.

## Consequences

- `infra/docker-compose.yaml` runs `redpanda` and `opensearch` (the first search
  read-model, ADR-0005). Both start with the root compose stack.
- A command to one named consumer sent as an event is a review smell: call its gRPC.
- Redpanda→Kafka is a config/runtime swap, not a code rewrite.

## Note (2026-12-24)

The outbox relay that "Producing an event" calls future work is built. The services that own a database and publish events write the event
in the same transaction and a relayer publishes it (first described in ADR-0009; shared code in `packages/go/pkg/outbox`).

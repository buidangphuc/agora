# Data and events

How data moves between services: databases, the outbox, Kafka topics, retries, dead letters and caches.
The contexts and who may call whom are in [CONTEXT_MAP.md](CONTEXT_MAP.md); the broker decision is
[ADR-0002](../adr/0002-async-broker.md), the search read model is [ADR-0005](../adr/0005-search-read-model.md).

## 1. Overview (CQRS and events)

```
seller ─▶ listing ──one transaction──▶ PostgreSQL (listing_db)
                                        ├─ listings, listing_variants, ...
                                        └─ outbox_events
                                               │  relayer inside the listing process (polls every 1 s)
                                               ▼
                                        Kafka topic listing.events (key = listing id)
                                               │
                                               ▼
                                        search-indexer ──versioned writes──▶ OpenSearch index `listings`
                                                                             (read model)
```

`listing` sends two event types on `listing.events`: `ListingChanged` (create, update, delete) and `ListingStockChanged`.
`server resend` of `listing` sends one `ListingChanged` (UPDATED) for every listing again, to fill a new field in the read models.

The `search` indexer (group `search.indexer`) also consumes `order.events` (`platform.order.v1.ListingSalesChanged`, key `listing_id`, from `order`) and `engagement.events` (`platform.engagement.v1.ListingRatingChanged`, key `listing_id`, from `engagement`) to project `sold_count`, `rating_avg` and `review_count` into OpenSearch.

### Behaviour events (analytics stream)

Views, clicks, add-to-cart and impressions do not go through a service database or `listing.events`. The gateway receives
them on `POST /api/track` and produces them directly to their own topic, without an outbox. `analytics` loads them into the
DuckDB warehouse.

| Kafka topic | Payload type |
|---|---|
| `analytics.events` | `platform.analytics.v1.TrackingEvent`, wrapped in `platform.events.v1.EventEnvelope` |

### Topic catalog

`infra/compose/topics.txt` lists every topic of the local stack; `infra/gitops/platform/infra/redpanda.yaml` creates them in
the cluster. The value of every record is an `EventEnvelope`.

| Topic | Producer | Consumer group and its dead-letter topic |
|---|---|---|
| `listing.events` | `listing` | `search.indexer` (`search-indexer.listing.events.dlq`), `engagement.feed` and `notification.listing` (both `listing.events.dlq`), `analytics.listing-attrs` (`listing.events.analytics.dlq`) |
| `order.events` | `order` | `payment.settlement` (`order.events.payment-settlement.dlq`), `notification.order` (`order.events.dlq`), `referral.order` (`order.events.referral.dlq`), `search.indexer` (`search-indexer.order.events.dlq`), `logistics.orders` (`order.events.logistics.dlq`), `analytics.tracking` (`analytics.events.dlq`), `analytics.ga4-relay` (`analytics.ga4-relay.dlq`) |
| `payment.events` | `payment` | `order.payment` (`payment.events.dlq`), `notification.payment` (`payment.events.notification.dlq`) |
| `engagement.events` | `engagement` | `order.dispute` (`engagement.events.order.dlq`), `search.indexer` (`search-indexer.engagement.events.dlq`), `analytics.engagement` (`engagement.events.analytics.dlq`) |
| `shop.events` | `shop` | `listing.shop` (`shop.events.listing.dlq`), `promotion.shop` (`shop.events.promotion.dlq`) |
| `logistics.events` | `logistics` | `order.logistics` (`logistics.events.order.dlq`), `notification.parcel` (`logistics.events.notification.dlq`) |
| `referral.events` | `referral` | `promotion.referral` (`referral.events.promotion.dlq`), `notification.referral` (`referral.events.notification.dlq`) |
| `chat.events` | `chat` | `notification.chat` (`chat.events.dlq`) |
| `identity.events` | `identity` | one erasure group per service that holds user data (`identity.events.<service>.dlq`), `listing.identity` (`identity.events.dlq`), `payment.account-status` (`identity.events.payment-status.dlq`), `promotion.identity` (`identity.events.promotion.dlq`), `promotion.account-status` (`identity.events.promotion-status.dlq`), `referral.identity` (`identity.events.referral-signup.dlq`), and the gateway, which reads the topic without a group to fill its list of revoked sessions |
| `analytics.events` | `gateway` | `analytics.tracking` (`analytics.events.dlq`), `analytics.ga4-relay` (`analytics.ga4-relay.dlq`), `recsys.nearline` |

Event types per topic: the Events section of the producer's README and of CONTEXT_MAP.md.

`payment` keeps the proceeds of an order held until it has read `OrderReturnsClosed` from `order.events`, and stores
the released order ids in `released_orders`. An older `payment` drops that event, so `payment` is released before `order`.

`payment` keeps the account status of each user in `payment_account_status`, from `UserStatusChanged` and `UserErased`,
in a group that reads `identity.events` from the beginning. It refuses a payout of a banned seller until staff release it.

`analytics` takes the sale of an order paid online from `OrderPaidEvent` and that of a cash order from `OrderCompleted`, which
carries the lines, what was undone before and when the order was placed. `UndoDecided` corrects both, dated on the sale.

`payment` books `UndoDecided` under the undo id: one row of `payment_undos`, with the amounts of the undo, the goods paid
and undone and whether all goods are undone, and the batches of the balanced ledger (`ledger_batches`, `ledger_entries`,
every batch sums to 0). It answers with `UndoMoneyChanged` on `payment.events`, and `order` repeats a request for an
answer with `UndoMoneyRepeated` on `order.events`.

`order` computes one stage of a claim, a refund or a cancel from its own rows, never stores it, and puts it into
`ReturnChanged`, `UndoDecided` and `UndoProgressed` and into `ListOrderUndos` and the queues of staff.

---

## 2. Transactional outbox

A service that writes to PostgreSQL and then calls Kafka can fail between the two:

1. The database commit succeeds and Kafka times out: the event is lost and the read model stays old.
2. Kafka accepts the event and the database rolls back: the read model shows data that does not exist.

So the event is a row in an outbox table, written in the same transaction as the business change. The table is created by
the service's own migrations; the shared shape is `SchemaSQL` in `packages/go/pkg/outbox/schema.go` (`event_id`,
`aggregate_type`, `aggregate_id`, `event_type`, `payload`, `topic`, `seq`, `status`, `attempts`, ...). The payload is the
serialized envelope, not JSON.

| Service | Outbox table |
|---|---|
| `identity` | `identity_outbox_events` |
| `listing` | `outbox_events` |
| `order` | `order_outbox_events` |
| `payment` | `payment_outbox_events` |
| `promotion` | `promotion_outbox` |
| `referral` | `referral_outbox_events` |
| `shop` | `outbox_events` |
| `logistics` | `outbox_events` |
| `engagement` | `engagement_outbox_events` |
| `chat` | `chat_outbox_events` |

A relayer (`packages/go/pkg/outbox`) runs inside each of these services. There is no CDC tool such as Debezium.

- It polls every `OUTBOX_POLL_INTERVAL` (1 s), claims up to `OUTBOX_BATCH_SIZE` (100) rows for `OUTBOX_CLAIM_LOCK` (60 s)
  and publishes them with the aggregate id as the key.
- Delivery is at least once. A row that was published but not marked is sent again.
- A failed publish is retried without a limit, with a backoff from 1 s up to 5 minutes, so an outage of Kafka heals by itself.
- Only an error in the record itself (for example, a message that is too large) parks the row as `failed`. A parked row blocks
  the later events of the same aggregate until it is requeued or deleted.

---

## 3. Keys and partitions

- **Key.** The key is the aggregate id: the listing id on `listing.events`, the order id for order events, and so on. Events
  of one listing therefore stay in one partition and in order. On `analytics.events` the key is the session id when there is one.
- **Order across topics.** There is none. The search index guards each write with a version taken from `occurred_at`, so an
  old event does not overwrite a newer one.
- **Partition count.** Both the local stack and the cluster create every topic with 1 partition and 1 replica
  (`rpk topic create ... -p 1 -r 1`). More consumer instances in one group do not add throughput until a topic has more
  partitions.

---

## 4. Retries and dead letters

The shared consumer loop is `packages/go/pkg/consume`.

```
record ─▶ handler ─ok─▶ commit the offset
             │
             ├─ error ─▶ retry with a doubling delay (from 100 ms, at most 30 s) until the retry budget ends
             │                                                   │
             └─ permanent error or panic ───────────────────────┴─▶ dead-letter topic ─▶ commit the offset
```

1. **Retry.** The delay doubles from 100 ms and has no jitter. The Go services use a budget of 25 s per record. The dispute
   and erasure consumers of `order` retry until the handler succeeds.
2. **Dead letter.** A record that cannot be decoded, or that still fails after the budget, goes to the dead-letter topic of
   the group (see the topic catalog). The original key, value and headers are kept, and these headers are added: `dlq-error`,
   `dlq-source-topic`, `dlq-source-partition`, `dlq-source-offset`, `dlq-source-group`.
   The `search` indexer parks on `search-indexer.<topic>.dlq`: `search-indexer.listing.events.dlq`, `search-indexer.order.events.dlq`, `search-indexer.engagement.events.dlq` (created by `redpanda-init` from `infra/compose/topics.txt`).
3. **Blocking.** While a record is retried, its partition waits. After the record is parked, the next one is handled. A
   failure to write the dead letter or to commit is retried and never skips the record.
4. **Replay.** `packages/go/cmd/dlq-redrive` sends parked records back to their source topic (`-dlq-topic`, `-dry-run`,
   `-max`). It is run by hand. No alert watches the dead-letter topics.
5. **Duplicates.** Handlers must accept the same event twice. `order`, `notification`, `listing`, `promotion` and `referral`
   store the ids of processed events; the search index uses the version guard.

The Python consumers of `ai` and `recsys` have their own loops. Their erasure consumers park a record they
cannot decode on `identity.events.ai.dlq` and `identity.events.recsys.dlq`. `recsys.nearline` skips a record it cannot decode
and has no dead-letter topic.

---

## 5. Caches and derived data

There is no shared cache in front of PostgreSQL or OpenSearch, and no key that an event invalidates. The Go services read
their own database on each request; `search` reads OpenSearch. What is kept in memory or in Redis:

| Where | What | Lifetime |
|---|---|---|
| `gateway`, in memory | the public keys of `identity` | `JWKS_CACHE_TTL`, 300 s |
| `gateway`, in memory | revoked session ids, from `identity.events` | until the token would expire |
| Redis DB 0 | recommendation lists that `recsys` writes and `ai` reads; nearline signals; rate limits, quotas and chat history of `ai` | set by each writer |
| Redis DB 2 | online features from `featurestore` | set by the job |
| Redis DB 3 | demand forecasts from `forecast`, read by `analytics` | set by the job |
| Redis DB 4 | embedding cache of `modelserve` | `EMBED_CACHE_TTL_SECONDS` (compose: 3600 s) |
| Redis DB 5 | tag taxonomy of `ai` (`tagtax:v1:*`) | no expiry |

The database numbers are those of the local stack (`infra/compose/services.yaml`).

# search

Search and discovery read-model for the Agora marketplace (Go). It owns the OpenSearch index
`listings`, a projection built by consuming `listing.events` (CQRS, ADR-0005), and the
`platform.search.v1.SearchService` gRPC API: lexical, semantic and hybrid (RRF) listing search,
facets, prefix suggest, and per-user saved searches. Saved searches live in this service's own
Postgres database (`search_db`).

Two binaries ship in one image, built by `infra/docker/go.Dockerfile` with `UNIT=contexts/catalog/search`:

| Binary | Entry | Role | Compose service |
|---|---|---|---|
| `/server` (default) | `cmd/server` | gRPC query API on `:50052` | `search` (container `search`) |
| `/indexer` | `cmd/indexer` | Kafka consumer that writes the index | `search-indexer` |

The gateway reaches it through `UPSTREAM_SEARCH_ADDR=search:50052`; ai calls
`GetListingStock` directly at `RECS_SEARCH_ADDR=search:50052`.

## Contract

Source: `contracts/platform/search/v1/search.proto`. Authorization is read from the
gateway-forwarded `x-principal-id` / `x-principal-type` / `x-principal-scopes` metadata
(ADR-0003); this service does not verify JWTs. A missing principal gives `Unauthenticated`, a
missing scope gives `PermissionDenied`.

| RPC | Required scope | Notes |
|---|---|---|
| `SearchListings` | `search:read` | `search_mode` HYBRID / LEXICAL / SEMANTIC; filters (`category_id`, `seller_id`, `shop_id`, `currency`, `status`, `in_stock="true"`, `brand_code`, `origin_country`, `tag.<group>`, `sku.<group>`; any other key is `InvalidArgument`), category, price range, sort; `min_rating` 0..5 keeps listings with `rating_avg >= min_rating` (outside 0..5 is `InvalidArgument`); returns hits (with `stock`, `sold_count`, `rating_avg`, `review_count`, `seller_id`) and facets |
| `Suggest` | `search:read` | Prefix completion over titles; default limit 5, max 20 |
| `SaveSearch` | `search:write` | User principals only, like the three saved-search RPCs below (a service principal is `PermissionDenied`). Needs a non-empty `query` or at least one filter; the words are trimmed and at most 200 characters (`SAVED_SEARCH_TOO_LONG`); the same words (case ignored) and filters return the stored row; `filters_json` must be a JSON object of string values with the filter keys of `SearchListings` plus `min_price`, `max_price` and `min_rating` |
| `ListSavedSearches` | `search:read` | Caller's own searches, newest first |
| `DeleteSavedSearch` | `search:write` | Owner-scoped; another user's id returns `NotFound` |
| `RunSavedSearch` | `search:read` | Owner-scoped; re-runs the saved query and filters (first page, size 10) |
| `GetListingStock` | principal type `service` + `search:read` | 1..10 ids; one entry per id in request order; `stock` set only for a live listing with projected stock (0 is present), absent for tombstoned, unprojected or unknown ids; `Unavailable` when the index fails or exceeds 200 ms; `InvalidArgument` outside 1..10 or an empty id; user and anonymous callers are refused |

Behaviour of `SearchListings`:

- Page size default 10, max 50; the cursor is an integer offset (a non-numeric or negative cursor means 0). `SearchListings` and `ListSavedSearches` fail `InvalidArgument` `page out of range` when `offset + page size` exceeds 10000, before OpenSearch is called.
- Default mode is HYBRID when `ENABLE_HYBRID_SEARCH=true` and the query is non-empty, otherwise LEXICAL.
- Lexical: `title^2` and `description` as written, plus `title.folded` and `description.folded^0.5` (lowercase, ASCII
  folding: 'dien thoai' finds 'Điện thoại'), plus term and price filters. The two scores add up, so the exact text ranks
  before a word that differs only by its accents. `Suggest` reads the title in both forms too. Both legs
  share `buildFilterClauses`: the published-only default, and `in_stock="true"` as `stock > 0`
  (a listing with no projected stock does not match). Any other `in_stock` value is `InvalidArgument`.
- Sort: `SORT_BY_NEWEST` is `created_at` desc (unknown last), ties by `id`; equal prices of
  `PRICE_ASC` / `PRICE_DESC` are ordered by `id` too. A HYBRID (or defaulted) request with one of
  these sorts is served by the lexical leg with that sort and page; RRF only runs for relevance order.
- `SORT_BY_BEST_SELLING` is `sold_count` desc (missing counts as 0), then `created_at` desc (unknown last), then `id` asc;
  it runs only the lexical leg in every search mode. `SearchHit` carries `sold_count`, `rating_avg` and `review_count`
  (0 when nothing is projected). `RunSavedSearch` reads the `filters_json` keys `min_price`, `max_price`
  (whole numbers of 0 or more) and `min_rating` (0..5) as strings; anything else is `InvalidArgument`, absent is 0.
- Attribution: every `SearchListingsResponse` and `RunSavedSearchResponse` carries a fresh random 32-hex `request_id` and a
  `model_version` of `<mode>@<SEARCH_RANKER_VERSION>`, where mode is the leg that answered (`lexical`, `semantic`, `hybrid`, or
  `hybrid+rerank` when the reranker reordered the fused list; a fail-open answer reports the leg that served it). `RunSavedSearch`
  runs the same search as `SearchListings`, with no `search_mode` and no sort, and reports its mode.
- Semantic: embeds the query through modelserve `POST /embed`, then runs a `knn` query on `embedding`.
- Hybrid: runs lexical and semantic concurrently, always `HYBRID_FUSION_WINDOW` candidates per leg
  so that pages never repeat or skip a listing, then fuses by RRF: `sum(w_s / (k + rank_s))`, with `k = HYBRID_RRF_K`
  and weights `HYBRID_LEXICAL_WEIGHT` / `HYBRID_SEMANTIC_WEIGHT`.
- Fail-open: in HYBRID mode the query embed is bounded to 1.5 s. If it errors, times out, or semantic returns
  zero hits, the lexical list is returned. If lexical errors or returns zero hits, the semantic
  list is returned. Both failing returns an error. In SEMANTIC mode an embed or kNN failure
  falls back to lexical (there the embed is bounded only by the 2 s HTTP client timeout).
- Offsets at or beyond `HYBRID_FUSION_WINDOW` skip fusion and use plain lexical paging.
- Optional reranker (`ENABLE_RERANKER=true`): reorders the top 20 fused candidates through
  modelserve `/rerank`; on error the fused order is kept.
- Semantic floor: a k-NN candidate is kept only if its cosine similarity is >= `HYBRID_SEMANTIC_MIN_SCORE`
  (OpenSearch reports `(1 + cosine) / 2` for `cosinesimil`; the engine converts). k-NN has no
  natural cutoff, so without it a nonexistent term still returns its k nearest listings. The default 0.65
  is calibrated for `bge-small-en-v1.5` with `scripts/semantic_floor_probe.py`: related query/title pairs
  scored 0.697-0.892, unrelated pairs 0.363-0.666 with p90 0.600. The gap is narrow, so re-run the probe
  against real queries before trusting it in production (openspec semantic-floor-calibration). No lexical match and no semantic candidate above the floor
  returns zero hits, total 0.
- Filters constrain every leg: the structured filters (status, `in_stock`, category, seller, price,
  `tag.*`, `sku.*`) go into the k-NN query's own `filter` (faiss engine, efficient filtering), so the k
  neighbours are found among matching listings rather than post-filtered.
- Facets (`categories`, `sellers`, `brands`, `price_ranges`) are computed over the filtered lexical set (in hybrid,
  over the fused candidate set when it differs from the lexical set, via `FacetsForIDs`; the hybrid
  total is the fused count, at most `HYBRID_FUSION_WINDOW`, or the lexical total when that is larger than the window, not the k-NN leg's k);
  see `facetAggs` in `internal/index/facets.go` for buckets. `ratings` holds the cumulative buckets `4` and `3`
  (listings with `rating_avg` >= 4 and >= 3, zero counts included); it ignores `min_rating` but applies the other filters.
  It is an empty list when the index returns no aggregation.
  In semantic and hybrid modes the ratings buckets count the filtered corpus without the text query, because k-NN legs carry no text predicate; lexical applies the query.

- Dynamic facets (change `add-tag-classifier-filter-enrichment`): the filters `tag.<group>` (SPU tags,
  `facet_tags`) and `sku.<group>` (variants, nested `skus`) take tag slugs, comma-separated (OR inside a
  group, AND across). All `sku.*` conditions must hold on ONE in-stock variant. A malformed group or slug
  is `InvalidArgument` (also in saved searches). `Facets.tags` and `Facets.skus` in the response carry the
  per-group buckets, counting listings; `label` is the name of the tag in the taxonomy (`tag_labels` and
  `sku_labels` on the document, `group:slug=name`), empty for a listing indexed without it.
- Colour and size (`sku.color`, `sku.size`) come only from the variant options of the event, never from words. Their values and
  labels are the list `contracts/variant-options`: another value is `InvalidArgument`, and the facets return all values instead of 12.
- A price-range bucket carries `price_from` (inclusive) and `price_to` (exclusive); its key is an opaque id.

Consumes: modelserve over HTTP (`MODEL_SERVER_URL`: `/embed`, and `/rerank` when enabled), and, in
the indexer, ai's gRPC `AIService.ClassifyTags` (`UPSTREAM_AI_ADDR`, e.g. `ai:50060`; service
principal `service-search`, scope `ai.classify`, 2 s deadline; required). The query server makes no gRPC calls.

## Events

| Direction | Topic | Type | Key |
|---|---|---|---|
| Consumes | `listing.events` (`KAFKA_LISTING_TOPIC`), group `search.indexer` | `platform.events.v1.EventEnvelope` wrapping `ListingChanged`, `ListingStockChanged`; other types are ignored | not used by the handler |
| Consumes | `order.events` (`KAFKA_ORDER_TOPIC`), same group | `EventEnvelope` wrapping `platform.order.v1.ListingSalesChanged` (absolute `sold_count`, version = `changed_at` in ns); a malformed event is parked on the DLQ at once | not used by the handler |
| Consumes | `engagement.events` (`KAFKA_ENGAGEMENT_TOPIC`), same group | `EventEnvelope` wrapping `platform.engagement.v1.ListingRatingChanged` (absolute `average_rating` 0..5 and `review_count`, version = `changed_at` in ns); a malformed event is parked on the DLQ at once | not used by the handler |
| Consumes | `identity.events` (`IDENTITY_EVENTS_TOPIC`), group `search.erasure` (`KAFKA_ERASURE_CONSUMER_GROUP`) | `EventEnvelope` wrapping `platform.identity.v1.UserErased`; deletes every `saved_searches` row of the user in one statement (a replay deletes nothing more); other types are ignored; an undecodable envelope or an empty `user_id` is parked at once; the user id is logged only as a keyed fingerprint | not used by the handler |
| Produces | `identity.events.search.dlq` | the original erasure record, parked at once (malformed) or after the 25 s retry budget (store failure) | original key |
| Produces | `search-indexer.order.events.dlq`, `search-indexer.engagement.events.dlq` | the original record, parked at once (malformed) or after the 25 s retry budget (index failure) | original key |
| Produces | `search-indexer.listing.events.dlq` (`search-indexer.` + topic + `.dlq`) | the original record, parked at once (malformed) or after the 25 s retry budget (index failure) | original key |

Handling (`internal/events/listing.go`):

- Version guard: the document version is the envelope `occurred_at` in nanoseconds. Every
  whole-document write (upsert and delete) is one `scripted_upsert` guarded on `_source.version`
  (`writeScript`), so stale or redelivered events are no-ops.
- Sales and rating projection: each field group (`sold_count` + `sales_version`, `rating_avg` + `review_count` +
  `rating_version`) is applied only when its event version is strictly newer than the stored one, independent of the
  listing `version`. An event for an unknown listing creates a pending document (no `status`, `pending_at` set) that
  search never returns; the listing upsert merges its values and clears `pending_at`. An event not newer than a
  tombstone is ignored; a newer one is kept on the tombstone as pending. The sweep also deletes documents with no
  `status` and a `pending_at` older than `TOMBSTONE_TTL`, never a document that has a `status`.
- Deletes (`ListingChanged` DELETED) write a tombstone `{id, status: deleted, version, tombstoned_at}`. A `ListingChanged` at or
  before the tombstone's version (or with no `occurred_at`) is ignored; a newer one replaces it.
  Stock updates never touch a tombstone. `status=deleted` is hidden by the
  published-only default and rejected as a filter.
- `ListingChanged`: upsert, or delete when `CHANGE_TYPE_DELETED`. Title and description are
  embedded synchronously; on embed failure the document is indexed with `vector_pending=true`.
  `Listing.stock` replaces the stored stock only if the event is newer than `stock_version`. A
  CREATED event records `created_at` (its `occurred_at`; the earliest one wins, also when it
  arrives after a newer update).
- Pending vectors: every `VECTOR_SWEEP_INTERVAL` the indexer embeds the pending live documents again (`internal/vectorsweep`):
  it writes only `embedding` and `vector_pending=false`, and only if the document has not changed since it was
  read (`_seq_no` / `_primary_term`), so an event or a delete always wins. After 5 failures in a row a sweep
  stops, and the next one continues behind them. Each sweep that did something logs one line with counts; when
  OpenSearch refused a write, `last_write_error` gives the reason (listing id and status).
- Pending tags: every `TAG_SWEEP_INTERVAL` the indexer classifies the live documents with `tags_pending=true` again
  (`internal/tagsweep`), from the stored title, description, category and variants. It works like the sweep of pending
  vectors: it writes only if the document has not changed since it was read, stops after 5 failures in a row and logs one
  `tag sweep` line with counts. Colour and size of a variant stay as they are; its other attributes come from the new answer.
- `ListingStockChanged`: sets `stock` / `stock_version` when newer than `stock_version`
  (independent of the document version); never creates a document. An empty id, a negative stock
  or a missing `occurred_at` is malformed.
  Variants in the event update `stock` and `is_in_stock` of the matching nested `skus`, each only when the event is newer than
  the `stock_version` of that sku. A `ListingChanged` follows the same rule, so a late event of one variant is neither lost
  behind an event of another variant nor able to roll it back.
- A malformed event is `consume.Permanent` and parked on the DLQ at once without retries: a payload that cannot be
  decoded, an empty listing id (listing, stock, sales and rating handlers), a negative `stock`, `sold_count` or
  `review_count`, an `average_rating` outside 0..5, a stock event without `occurred_at`, or a sales or rating event
  without `changed_at`.
- Offsets are committed only after a record is handled or parked. Each consumer polls one record
  at a time and retries it with exponential backoff (100 ms base, 30 s cap) for at most 25 s
  from its first failure (`RetryBudget` of `packages/go`), then the DLQ. If the DLQ write fails the
  indexer exits without committing.

## Data

- OpenSearch index `listings` (`OPENSEARCH_INDEX`), owned by this service and rebuildable by
  replaying the topic. `EnsureIndex` creates it at startup in both binaries; the mapping
  (including the 384-dimension `knn_vector`, faiss, cosine) is in `internal/index/mapping.go`.
  The index sets `knn.advanced.approximate_threshold` to -1, so OpenSearch compares every vector and builds no HNSW
  graph: the graph missed the nearest listing and SEMANTIC mode then answered nothing. The cost grows with the number of
  listings (about 12 ms at 90,000). An index created before this setting keeps its engine until it is rebuilt.
- Postgres `search_db`, table `saved_searches` (`id`, `user_id`, `query`, `filters` JSONB,
  `created_at`; index on `(user_id, created_at DESC)`), from `contexts/catalog/migrations/search/0001_init.{up,down}.sql`;
  `0002` limits `query` to 200 characters and makes a search unique per user, words and filters.
  The server and the indexer log in as `search_app`, which reads and writes rows only.
- Neither binary holds a migration or migrates at boot. The image `agora-catalog-migrations`
  (`infra/docker/migrations.Dockerfile`, argument `search`) applies the SQL as the role `search_owner`. In root
  compose, the `search-migrate` one-shot runs it and `search` and `search-indexer` depend on it. Standalone, run
  `make migrate UNIT=contexts/catalog/search` with a `DATABASE_URL` of the login `search_migrator`.
- The server always uses the Postgres store (the DB is pinged at startup and the server fails
  to start if it is unreachable). There is no in-memory fallback.

## Configuration

Source of truth: `internal/config/config.go`. `make check-env UNIT=contexts/catalog/search` (`TestEnvExampleInSync`) fails
if `.env.example` and the config structs drift in either direction.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | none | required: `local`, `test`, `staging` or `prod` (`stage` and `production` are accepted) |
| `LOG_LEVEL` | `info` | |
| `LOG_JSON` | `true` | |
| `GRPC_HOST` | `0.0.0.0` | |
| `GRPC_PORT` | none | required by both binaries (`.env.example`: `50052`); the indexer serves only the health service on it |
| `GRPC_REFLECTION_ENABLED` | `false` | refused unless `ENV` is `local` or `test`; root compose sets `true` |
| `SHUTDOWN_GRACE` | `10s` | |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | delay between failing readiness and stopping |
| `OPENSEARCH_URL` | `http://localhost:9200` | required non-empty |
| `OPENSEARCH_INDEX` | `listings` | |
| `MODEL_SERVER_URL` | `http://localhost:8100` | modelserve base URL (embed, rerank); 2 s HTTP client timeout |
| `ENABLE_HYBRID_SEARCH` | `true` | |
| `ENABLE_RERANKER` | `false` | |
| `HYBRID_FUSION_WINDOW` | `200` | |
| `HYBRID_RRF_K` | `60` | |
| `HYBRID_LEXICAL_WEIGHT` | `1.0` | values <= 0 fall back to 1.0 |
| `HYBRID_SEMANTIC_WEIGHT` | `1.0` | values <= 0 fall back to 1.0 |
| `HYBRID_SEMANTIC_MIN_SCORE` | `0.65` | minimum cosine similarity (-1..1) of a semantic candidate; <= -1 disables the floor |
| `SEARCH_RANKER_VERSION` | `v1` | suffix of the `model_version` on search responses; an empty value keeps `v1` |
| `KAFKA_BROKERS` | `localhost:9092` | indexer only; comma-separated; required in staging and prod |
| `KAFKA_CONSUMER_GROUP` | `search.indexer` | indexer only |
| `KAFKA_LISTING_TOPIC` | `listing.events` | indexer only |
| `KAFKA_ORDER_TOPIC` | `order.events` | indexer only; sales events; one consumer client per topic on `KAFKA_CONSUMER_GROUP`; a missing topic does not stop startup because the clients use `AllowAutoTopicCreation`, which only works when the broker allows auto-create |
| `KAFKA_ENGAGEMENT_TOPIC` | `engagement.events` | indexer only; rating events; same as above |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | indexer only; erasure consumer topic |
| `KAFKA_ERASURE_CONSUMER_GROUP` | `search.erasure` | indexer only; erasure consumer group |
| `UPSTREAM_AI_ADDR` | `""` | required by the indexer; ai gRPC address for tag classification (`ai:50060` in compose) |
| `TOMBSTONE_TTL` | `336h` | indexer only; tombstone retention from when the indexer applied the delete; must be a positive duration; invalid values fail startup |
| `TOMBSTONE_PURGE_INTERVAL` | `1h` | indexer only; how often expired tombstones are purged; must be a positive duration; invalid values fail startup |
| `VECTOR_SWEEP_INTERVAL` | `1m` | indexer only; how often documents with `vector_pending=true` are embedded again; must be a positive duration; invalid values fail startup |
| `TAG_SWEEP_INTERVAL` | `1m` | indexer only; how often documents with `tags_pending=true` are classified again; must be a positive duration; invalid values fail startup |
| `DATABASE_URL` | none | required by both binaries; `.env.example` supplies a local value |
| `DB_MAX_CONNS` | `10` | Postgres pool size |
| `LOG_KEY_FP_SECRET` | local default | indexer only; secret for log key fingerprints; required in staging and prod |
| `OTEL_ENABLED` | `false` | |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `""` | `.env.example` sets `http://localhost:4317`; the code default is empty |
| `OTEL_SERVICE_NAME` | `search` | `search-indexer` for the indexer |

## Run locally

Whole stack (root of the repo): `docker compose up -d --build`. This starts `search-migrate`,
`search`, `search-indexer`, OpenSearch and Redpanda.
The embeddings come from `modelserve`, which has a deterministic fake behind it (`tei-fake`), so hybrid search
works but says nothing about real semantic quality. Without `modelserve`, search degrades to lexical: new documents
are indexed with `vector_pending=true`, and the indexer logs one `vector sweep` warning per `VECTOR_SWEEP_INTERVAL`.
No `--profile jobs` is needed for this service.

Standalone, from the repository root (`make` does not load the file, export its variables first; set
`KAFKA_BROKERS=localhost:19092`, the host port of the local Redpanda):

```bash
docker compose up -d postgres opensearch redpanda
cp contexts/catalog/search/.env.example contexts/catalog/search/.env
make proto   # writes packages/go/gen; once, and after a proto change
make migrate UNIT=contexts/catalog/search                                        # with DATABASE_URL of the login search_migrator
GRPC_PORT=50053 make run UNIT=contexts/catalog/search BIN=indexer     # Kafka -> OpenSearch; health on :50053
make run UNIT=contexts/catalog/search                                            # gRPC on :50052
```

Smoke test (the principal is trusted metadata, so send it yourself; set `GRPC_REFLECTION_ENABLED=true`):

```bash
grpcurl -plaintext -H 'x-principal-id: anonymous' -H 'x-principal-type: anonymous' -H 'x-principal-scopes: search:read' -d '{"query":"laptop"}' \
  localhost:50052 platform.search.v1.SearchService/SearchListings
grpcurl -plaintext localhost:50052 grpc.health.v1.Health/Check
```

## Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make run UNIT=contexts/catalog/search` | `go run ./cmd/server` |
| `make run UNIT=contexts/catalog/search BIN=indexer` | `go run ./cmd/indexer` |
| `make build UNIT=contexts/catalog/search` | `go build ./...` |
| `make lint UNIT=contexts/catalog/search` | golangci-lint with the shared config |
| `make test UNIT=contexts/catalog/search` | tests with the race detector |
| `make check-env UNIT=contexts/catalog/search` | `.env.example` vs config drift gate |
| `make check UNIT=contexts/catalog/search` | merge gate: `go vet`, `make lint UNIT=contexts/catalog/search`, `make test UNIT=contexts/catalog/search` (Docker tests must run), `make check-env UNIT=contexts/catalog/search` |

Go 1.26. Dependency versions are those of the root `go.mod` (ADR-0023), shared by every Go unit.

## Spec and verification

- Feature manifest: `FEATURES.yaml` in this directory (250 features: 15 `automated`, 235 `not-testable`), with
  `automated` entries mapped to feature files in `e2e/tests/e2e/features/` (for example
  `search/search_stock_read_model.feature`, `search/hybrid_retrieval.feature`).
- Verify coverage: `make -C e2e features-check`; for an OpenSpec change,
  `make -C e2e spec-check CHANGE=<id>`.
- Changes are proposed and archived through OpenSpec (`openspec/changes/<id>`) per the root
  README lifecycle. Saved searches are covered by `search.saved-search-requires-auth` and the
  `search.srm-*` saved-search stock scenarios.

## Runbook: read-model fields after a deploy

- `EnsureIndex` adds the `additiveMapping` fields (`stock`, `stock_version`, `created_at`, `tombstoned_at`,
  the sales and rating fields, `pending_at` and the tag fields) to an existing index (idempotent put-mapping); documents indexed before that have no stock (`SearchHit.stock`
  absent, excluded by `in_stock`) and no creation time (sorted last by newest).
- Backfill by replaying the topic after deploying server and indexer:
  `rpk group seek search.indexer --to start` (stop the indexer first). The write guard makes
  the replay idempotent.
- Retention trade-off: an event older than a tombstone that is delivered after the tombstone was
  purged (`TOMBSTONE_TTL`, default 14 days) can resurrect the listing. A replay from the start
  processes events in order, so the delete is re-applied and re-arms the tombstone.
- `shop_id` comes from `ListingChanged`: a document written before has none and no search by shop returns it. After the release, run `server resend` of `listing` once, and again after any rollback of `listing` or `search`, once the new version is back.

## Runbook: recreate the index

An index created before the folded fields (`title.folded`, `description.folded`) still answers, but only for text with
its accents: `EnsureIndex` cannot add an analyzer to an open index. Recreate it once. `_reindex` copies `_source`, so
stock, sales, rating, vectors, tombstones and all version fields stay, and no topic is replayed (a replay can bring back
purged listings).

1. Stop `search-indexer` and `search`, so that nothing writes to the index or creates it too early.
2. Copy the index to a temporary one and compare the counts. Continue only when `failures` is empty and both counts are equal:

   ```bash
   curl -X PUT "$OPENSEARCH_URL/listings-copy" -H 'Content-Type: application/json' -d '{"mappings":{"enabled":false}}'
   curl -X POST "$OPENSEARCH_URL/_reindex?refresh=true" -H 'Content-Type: application/json' -d '{"source":{"index":"listings"},"dest":{"index":"listings-copy"}}'
   curl "$OPENSEARCH_URL/listings/_count"
   curl "$OPENSEARCH_URL/listings-copy/_count"
   ```

3. Delete the index and start `search`, which creates it with the new mapping:

   ```bash
   curl -X DELETE "$OPENSEARCH_URL/listings"
   ```

4. Copy the documents back, compare the counts again, start `search-indexer`, and delete the copy:

   ```bash
   curl -X POST "$OPENSEARCH_URL/_reindex?refresh=true" -H 'Content-Type: application/json' -d '{"source":{"index":"listings-copy"},"dest":{"index":"listings"}}'
   curl "$OPENSEARCH_URL/listings/_count"
   curl -X DELETE "$OPENSEARCH_URL/listings-copy"
   ```

Search answers errors between the steps 1 and 3 and misses listings until step 4 ends. For local demo data, dropping the
index and seeding again is shorter.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- The indexer opens Postgres (`DATABASE_URL`, `DB_MAX_CONNS`) for the erasure consumer only; it does not run migrations. The compose `search-indexer` service must receive `DATABASE_URL`.
- The indexer is ready (health service name `""`) only while each of its consumers reaches Kafka and can commit; `liveness` does not depend on Kafka, so an outage never restarts it. The query server has no Kafka check.
- The index mapping is created once; changing a field's type or analyzer needs a new index ("Runbook: recreate the index"; a new vector dimension also needs new vectors, so a replay of the topic). Adding fields does not: `EnsureIndex` puts `additiveMapping` onto an existing index at boot (`stock`, `created_at`, `facet_tags`, nested `skus`, `tags_pending`, ...), idempotently.
- Tags, nested SKUs and their names (`facet_tags`, `skus`, `tag_labels`, `sku_labels`) are written only from events indexed after the classifier was enabled. To backfill existing listings (or to pick up tags promoted in ai later), replay the topic: stop the indexer, move the consumer group `search.indexer` back to the earliest offset (for example `rpk group seek search.indexer --to start`), start it. The version guard makes the replay idempotent. `search-migrate` handles the saved-search Postgres only and plays no part.
- A classifier failure does not fail the event: the document gets `tags_pending` and keeps its stored tags (`writeScript`); the tag sweep repairs it once ai is back.
- Hybrid search fails open quietly (plain `log.Printf`); a missing modelserve shows up as lexical-only results, not errors.

## Known gaps

- In hybrid mode with more lexical matches than `HYBRID_FUSION_WINDOW`, `Total` is the lexical total, while the facets count the fused candidates (`fusedTotals` in `internal/retrieval/hybrid.go`).

## References

- Repo rules and ports: [`../../../AGENTS.md`](../../../AGENTS.md); lifecycle: [`../../../README.md`](../../../README.md)
- ADRs in `../../../docs/adr/`: 0001 proto distribution, 0002 async broker, 0003 auth model, 0004 observability, 0005 search read-model, 0011 model serving

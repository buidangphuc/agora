# tracking Specification

## Purpose

The tracking capability defines the platform's analytics event contract: behavioral events
(product view, click, add-to-cart, search-result impression) modeled once in
`contracts` and carried on a dedicated Kafka stream, separate from the
transactional per-service databases. Tracking events reuse `platform.events.v1.EventEnvelope`
(the domain payload wrapped and switched on its fully-qualified `type`) and ride the
`analytics.events` topic. This stream is the source for the data warehouse (DuckDB) and the downstream recommendation engine. Producers and consumers are defined by
later changes; this capability is the contract they depend on.

## Requirements

### Requirement: Analytics tracking events are defined in the contract

The platform contract SHALL define a `platform.analytics.v1.TrackingEvent` message in
`contracts/platform/analytics/v1/analytics.proto`, distinguishing at least the
event types VIEW, CLICK, ADD_TO_CART, and IMPRESSION via an `EventType` enum whose zero value is
`EVENT_TYPE_UNSPECIFIED` (values prefixed `EVENT_TYPE_*` per buf `ENUM_VALUE_PREFIX`). The message
SHALL carry the behavioral context needed for warehousing and recommendation (listing id, session
id, anonymous id, page/path, referrer, result position, search query) plus a
`map<string,string> properties` extension field, and SHALL NOT carry authenticated user identity in
its own fields (identity travels in the envelope's `principal`).

#### Scenario: Contract defines the four tracking event types

- **WHEN** a producer needs to record a product view, click, add-to-cart, or search impression
- **THEN** it can construct a single `platform.analytics.v1.TrackingEvent` with the corresponding
  `EventType`, without any new message type per event

### Requirement: Tracking events reuse the standard event envelope and a dedicated topic

The system SHALL transport tracking events using the existing `platform.events.v1.EventEnvelope`
(the `TrackingEvent` serialized into `payload`, with `type = "platform.analytics.v1.TrackingEvent"`),
on the dedicated Kafka topic **`analytics.events`** — separate from `listing.events` and from any
transactional database. The contract change SHALL be additive and non-breaking.

#### Scenario: Tracking event rides the shared envelope on its own topic

- **WHEN** the contract is generated in a consumer repo and a `TrackingEvent` is wrapped in an
  `EventEnvelope`
- **THEN** the envelope's `type` field identifies it as `platform.analytics.v1.TrackingEvent`, the
  payload round-trips (marshal/unmarshal) unchanged, and the agreed transport topic is `analytics.events`

#### Scenario: Contract passes lint and breaking-change checks

- **WHEN** `buf lint` and `buf breaking` run against `contracts`
- **THEN** both pass — the new `platform.analytics.v1` package introduces no lint violations and no
  breaking change to any existing package

### Requirement: The edge collector accepts browsing beacons and produces tracking events

The gateway SHALL expose a lightweight telemetry endpoint (`POST /api/track`) that accepts a
browser beacon describing a browsing action of type VIEW, CLICK, ADD_TO_CART, or IMPRESSION, maps
it to a `platform.analytics.v1.TrackingEvent` with the corresponding `EventType`, wraps it in a
`platform.events.v1.EventEnvelope` (`type = "platform.analytics.v1.TrackingEvent"`), and publishes
it to the Kafka topic `analytics.events`. Each event of a batch is validated on its own (see
`tracking-ingest-integrity`): invalid events are dropped, and only a body with no valid event is refused. The endpoint SHALL remain pure edge telemetry —
validate, stamp identity, forward — holding no business logic and owning no analytics storage
(architecture Rule 2).

#### Scenario: A browsing beacon becomes a tracking event on analytics.events

- **WHEN** the gateway receives a valid `POST /api/track` beacon for a product view
- **THEN** it publishes exactly one `EventEnvelope` to the `analytics.events` topic whose `type` is
  `platform.analytics.v1.TrackingEvent` and whose payload unmarshals to a `TrackingEvent` with
  `EventType = EVENT_TYPE_VIEW` and the beacon's behavioral context (listing id, session id,
  page/path)
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_tape_test.go` `TestTrackTapeMapsEveryField`; `edge/gateway/internal/events/publisher_test.go` `TestKafkaPublisherProducesKeyedRecordWithHeaders`

#### Scenario: A malformed beacon is rejected without producing

- **WHEN** the gateway receives a beacon with no recognizable event type or a malformed body
- **THEN** it responds with a client error and publishes nothing to `analytics.events`

### Requirement: Tracking events carry the resolved principal, never PII in the payload

The gateway SHALL set the `EventEnvelope.principal` from the edge-resolved principal (the same
`x-principal-*` identity resolved for every request; anonymous callers yield the anonymous
principal) and SHALL NOT copy authenticated user identity into `TrackingEvent` fields. The beacon
body SHALL carry only behavioral context (listing id, session id, anonymous id, page/path,
referrer, result position, query, and a `properties` map).

#### Scenario: Authenticated browsing attributes the event via the envelope

- **WHEN** a logged-in buyer's beacon is collected at the gateway
- **THEN** the produced `EventEnvelope.principal` identifies the buyer while the `TrackingEvent`
  payload contains no authenticated user id in its own fields
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventPrincipalFromCookie`; `packages/web/analytics/src/ecommerce.test.ts` `carries behavioral context only — no authenticated identity (no PII)`; `edge/gateway/internal/edge/collector_tape_test.go` `TestTrackTapeMapsEveryField`

### Requirement: Telemetry emission is best-effort and does not block browsing

The frontend SHALL fire the tracking beacon asynchronously (`navigator.sendBeacon`, or a
`keepalive` fetch fallback) so that recording an event never blocks or fails the user's browsing
action. The gateway producer SHALL be the Kafka producer in every environment (there is no no-op
producer and no `KAFKA_ENABLED` switch), SHALL log a produce failure without erroring the request,
and SHALL bound each publish by `TRACK_PUBLISH_TIMEOUT` (default 2 seconds).

#### Scenario: A browsing action still succeeds when the event cannot be delivered

- **WHEN** the buyer performs a tracked action (view, click, or add-to-cart) while the broker is unavailable
- **THEN** the browsing action completes normally and no user-visible error is shown
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackAcceptsBeaconWhenPublishFails`

#### Scenario: A stuck broker does not hold the browser request

- **WHEN** the broker accepts the connection but never acknowledges a record
- **THEN** the beacon is answered 202 within `TRACK_PUBLISH_TIMEOUT` plus 1 s
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackPublishIsBoundedByTimeout`

### Requirement: A consumer sinks tracking events from analytics.events into the warehouse

The system SHALL provide a `analytics` worker that consumes the Kafka topic `analytics.events`
with a consumer group, unmarshals each `platform.events.v1.EventEnvelope` whose
`type = "platform.analytics.v1.TrackingEvent"` into a `TrackingEvent`, and appends it to the
analytics warehouse. Envelopes of any other `type` SHALL be skipped without error, and the worker
SHALL own its warehouse storage exclusively (DB-per-service, Rule 3).

#### Scenario: A produced tracking event lands in the warehouse

- **WHEN** an `EventEnvelope` carrying a `TrackingEvent` is produced to `analytics.events`
- **THEN** the worker consumes it, unmarshals the payload, and the event's behavioral fields
  (event type, listing id, session id, page/path, occurred-at) plus the envelope principal appear
  as a row in the warehouse

#### Scenario: Non-tracking envelopes are ignored

- **WHEN** an envelope whose `type` is not `platform.analytics.v1.TrackingEvent` appears on the topic
- **THEN** the worker skips it without writing a row and without failing the consumer

### Requirement: Events are written in batches for throughput

The worker SHALL accumulate tracking events and flush them to the warehouse in batches (target
throughput ~100 events/second), bounded by a batch size and a max flush interval so that a partial
batch is not held indefinitely. A flush failure SHALL NOT silently drop events: the batch is retried for 25 s counted from its first failure, and offsets are
committed only after a successful write or after the batch is parked on `KAFKA_DLQ_TOPIC` once that retry budget is spent. A parked record keeps its key and headers and carries `ga_client_id` only when `consent.analytics` is true.

#### Scenario: A burst of events is written as batches

- **WHEN** a burst of tracking events arrives on `analytics.events`
- **THEN** the batch handler returns nil only after the writer holds the tracking rows of the batch, and returns the writer's error unchanged when a write fails, so the SDK does not commit a batch that was neither written nor parked (the broker-side commit is proven by "A batch that cannot be written is parked, not dropped" and "A 1000-event burst is written at 100 events/s or faster")
- **VERIFIED BY**: `analytics` `internal/events` `TestBatchHandlerWritesTrackingAndOrderFactsThenAcknowledges`

#### Scenario: A batch that cannot be written is parked, not dropped

- **WHEN** the warehouse write of a batch keeps failing until its retry budget is spent
- **THEN** every record of the batch is on `KAFKA_DLQ_TOPIC` with its original key and value (`ga_client_id` blanked when the record has no analytics consent) before its offset is committed, and the next batch is processed
- **VERIFIED BY**: `analytics` `internal/app` `TestPoisonBatchIsDeadLetteredWithinTheRetryBudget`

#### Scenario: A 1000-event burst is written at 100 events/s or faster

- **WHEN** 1000 tracking events are produced to `analytics.events` on a Redpanda broker in one burst and the consumer runs on a DuckDB file in a temporary directory with the default `BATCH_MAX_SIZE` (500) and `BATCH_FLUSH_INTERVAL_SECONDS` (2)
- **THEN** the warehouse holds 1000 tracking rows within 10 s of the first produce (at least 100 events/s) and the group offset on `analytics.events` equals the produced end offset
- **VERIFIED BY**: `analytics` `internal/app` `TestBurstOf1000EventsIsWrittenAtOrAbove100PerSecond`

### Requirement: Client data layer
The frontend SHALL push GA4 ecommerce events to `window.dataLayer`, SHALL push `{ ecommerce: null }` before every ecommerce push, and SHALL NOT throw into UI components or during SSR.

#### Scenario: dataLayer receives ecommerce items
- **WHEN** a product list of 3 items renders
- **THEN** `window.dataLayer` contains a `view_item_list` entry whose `ecommerce.items` has length 3 and is immediately preceded by `{ ecommerce: null }`
- **VERIFIED BY**: `apps/buyer/src/features/tracking/listImpressions.test.tsx` `[dataLayer receives ecommerce items] a grid of 12 pushes ONE view_item_list entry with 12 items`; `packages/web/analytics/src/data-layer.test.ts` `[dataLayer receives ecommerce items] view_item_list with 3 items is preceded by { ecommerce: null }`

#### Scenario: Dispatch during SSR is a no-op
- **WHEN** the dispatcher is called while `window` is undefined
- **THEN** the call returns without throwing and no beacon is queued
- **VERIFIED BY**: `packages/web/analytics/src/fanout.test.ts` "[Dispatch during SSR is a no-op] no window: returns without throwing and queues nothing"; `packages/web/analytics/src/data-layer.test.ts` "[Dispatch during SSR is a no-op] pushDataLayer without window returns without throwing"

#### Scenario: Failing transport does not surface an error
- **WHEN** the `/api/track` fetch rejects
- **THEN** the queue retries once with the same body and no exception reaches the calling component
- **VERIFIED BY**: `packages/web/analytics/src/fanout.test.ts` "[Failing transport does not surface an error] rejected fetch: no throw into caller, one retry with same body"

### Requirement: Conditional GTM loading
The frontend SHALL load the GTM script only when `NEXT_PUBLIC_GTM_ID` is non-empty.

#### Scenario: No GTM when ID is empty
- **WHEN** a page loads with `NEXT_PUBLIC_GTM_ID` empty
- **THEN** the DOM has no `googletagmanager.com` script and the browser issues 0 requests to `googletagmanager.com`
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/destinations/gtm.test.ts` "[Empty GTM id keeps GTM off even with consent] NEXT_PUBLIC_GTM_ID=%j adds no script"

#### Scenario: GTM loads when ID is set
- **WHEN** a page loads with `NEXT_PUBLIC_GTM_ID=GTM-TEST`
- **THEN** exactly 1 script element with `id=GTM-TEST` in its `src` is present
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/destinations/gtm.test.ts` `[Accept analytics loads GTM and updates consent] default(all denied) then update(analytics granted) precede exactly 1 GTM script`; `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Accept analytics loads GTM and updates consent] clicking Accept all in the banner loads GTM`

#### Scenario: No external request to Google in e2e
- **WHEN** a page loads in the e2e stack with `NEXT_PUBLIC_GTM_ID=GTM-TEST`
- **THEN** the GTM script is served by the mock (stub response to the intercepted `googletagmanager.com` / `google-analytics.com` route) and 0 requests leave the stack to Google hosts
- **VERIFIED BY**: `e2e/tests/e2e/support/world.py`, which answers the Google requests of a context that starts with analytics consent

### Requirement: Data layer privacy
The frontend SHALL push to `window.dataLayer` only allowlisted keys, SHALL nest caller-supplied `properties` under a single `properties` key (never spread at top level, never overriding the reserved keys `event` and `ecommerce`), and SHALL scrub `search_term`, `page_path` and `page_referrer` the same way the gateway does (emails, phone numbers, digit runs of 13+; referrer reduced to `scheme://host/path`).

#### Scenario: Caller properties cannot override reserved keys or leak to top level
- **WHEN** a dispatch passes `properties` of `{ event: "purchase", ecommerce: { value: 1 }, email: "a@b.vn", note: "x" }`
- **THEN** the pushed entry's top-level `event` and `ecommerce` are the dispatcher's own values, the top level has no `email` or `note` key, and only allowlisted keys appear under the single `properties` key
- **VERIFIED BY**: `packages/web/analytics/src/data-layer.privacy.test.ts` "[Caller properties cannot override reserved keys or leak to top level]"

#### Scenario: Search term and path are scrubbed in the dataLayer
- **WHEN** a search is dispatched with `search_term` "iphone lan.nguyen@gmail.com 0912345678 1234567890123" and `page_path` "/search?q=0912345678"
- **THEN** the dataLayer entry holds `search_term` "iphone [email] [phone] [number]" and `page_path` "/search?q=[phone]", and no raw email or digit run is present
- **VERIFIED BY**: `packages/web/analytics/src/data-layer.privacy.test.ts` "[Search term and path are scrubbed in the dataLayer]"

#### Scenario: Referrer is reduced to scheme host path
- **WHEN** a page view is dispatched with `page_referrer` "https://shop.example.vn/p/12?email=a@b.vn#x"
- **THEN** the dataLayer entry holds `page_referrer` "https://shop.example.vn/p/12"; a referrer of "not a url" becomes ""
- **VERIFIED BY**: `packages/web/analytics/src/data-layer.privacy.test.ts` "[Referrer is reduced to scheme host path]"

### Requirement: Batched beacon queue and item fan-out
The frontend SHALL fan a multi-item event out into one beacon per item sharing one `event_group_id`, and SHALL send queued beacons as one array in a single POST to `/api/track`, flushing at 20 events, 2 s idle, or `visibilitychange: hidden`. When the queued beacons exceed 100 events or 64 KiB of UTF-8, the frontend SHALL send them in order in several requests that each stay inside both limits, and SHALL send every beacon once.

#### Scenario: One request per rendered list
- **WHEN** a grid of 12 items renders and 2 s elapse
- **THEN** the browser sends exactly 1 `POST /api/track` whose body is an array of 12 beacons
- **VERIFIED BY**: `apps/buyer/src/features/tracking/listImpressions.test.tsx` `[One request per rendered list] a grid of 12 sends exactly 1 POST /api/track with 12 beacons`

#### Scenario: Size flush boundary
- **WHEN** the 20th beacon is enqueued
- **THEN** the queue flushes immediately in one request carrying 20 beacons
- **VERIFIED BY**: `packages/web/analytics/src/fanout.test.ts` "[Size flush boundary] 19 beacons stay queued; the 20th flushes immediately as one request of 20"

#### Scenario: Page hidden flushes pending beacons
- **WHEN** `visibilitychange` fires with state hidden while 3 beacons are queued
- **THEN** the queue sends those 3 beacons before the page is suspended
- **VERIFIED BY**: `packages/web/analytics/src/fanout.test.ts` "[Page hidden flushes pending beacons] visibilitychange hidden with 3 queued sends all 3 before any timer"

#### Scenario: Fan-out rows share a group id
- **WHEN** a `view_item_list` of N=5 items is dispatched
- **THEN** 5 beacons are produced, each with a distinct `event_id`, the same non-empty `event_group_id`, and its own `position`, `price`, `item_list_id`
- **VERIFIED BY**: `apps/buyer/src/features/tracking/listImpressions.test.tsx` `[Fan-out rows share a group id] the 12 beacons share one non-empty eventGroupId and have distinct eventIds, positions and item_list_id home_feed`

#### Scenario: A large buffer leaves in requests the collector accepts
- **WHEN** 19 beacons wait and a list of 182 more is enqueued
- **THEN** the queue sends requests of 100, 100 and 1 beacons in the order of the queue, and each beacon once
- **VERIFIED BY**: `packages/web/analytics/src/queue.limits.test.ts` "a buffer of %i events leaves in requests of %j"

#### Scenario: Long texts never push a request over 64 KiB
- **WHEN** 119 beacons with paths of 512 characters are flushed, in ASCII and in Vietnamese
- **THEN** no request body is over 65536 bytes and each beacon is sent once
- **VERIFIED BY**: `packages/web/analytics/src/queue.limits.test.ts` "%s never push a request over 64 KiB"; `packages/web/analytics/src/queue.limits.test.ts` "a request of exactly 64 KiB stays whole and one more byte splits it"

### Requirement: Edge collector aliases and batch cap
The gateway SHALL accept a single beacon or an array of at most 100 beacons, SHALL map the GA4 aliases `view_item` (view), `select_item` (click) and `view_item_list` (impression) to canonical `EventType`, and SHALL reject an oversized batch atomically.

#### Scenario: GA4 alias accepted
- **WHEN** a beacon with type `view_item_list` and ecommerce fields is posted
- **THEN** the gateway publishes a `TrackingEvent` with the canonical impression type and the same `item_list_id`, `currency`, `value`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` TestHandleTrackEcommerceBatchAndGA4Aliases

#### Scenario: Batch of 101 rejected
- **WHEN** an array of 101 beacons is posted to `/api/track`
- **THEN** the gateway responds 400 and publishes 0 messages
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` TestHandleTrackExceedsBatchLimit

#### Scenario: Batch of exactly 100 accepted
- **WHEN** an array of 100 valid beacons is posted
- **THEN** the gateway responds 2xx and publishes 100 messages
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_boundary_test.go` TestBoundaryExactly100BatchAccepted

#### Scenario: Malformed event does not drop its siblings
- **WHEN** a batch of 10 contains 1 beacon with an unknown event type
- **THEN** the gateway publishes 9 messages and drops the invalid one
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_integrity_test.go` TestTrackMixedBatchDropsOnlyInvalid

#### Scenario: Anonymous caller allowed
- **WHEN** a request without a bearer token posts a valid beacon
- **THEN** the gateway publishes the event with a principal of type PRINCIPAL_TYPE_ANONYMOUS (no authenticated identity) and responds 2xx
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_boundary_test.go` TestBoundaryAnonymousCallerAllowed

### Requirement: Edge handler latency
The `/api/track` handler SHALL process a 100-event batch with p99 latency below 50 ms, excluding the broker path.

#### Scenario: Handler p99 under budget
- **WHEN** a Go benchmark posts 1000 requests of 100 valid events each to the handler with a fake publisher
- **THEN** the measured p99 latency is below 50 ms
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_boundary_test.go` TestBoundaryHandlerP99UnderBudget

#### Scenario: Oversized body rejected without publishing
- **WHEN** a request body larger than 64 KiB is posted
- **THEN** the handler responds with a 4xx status and publishes 0 messages
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_boundary_test.go` TestBoundaryOversizedBodyRejectedWithoutPublishing

### Requirement: Ecommerce columns in Parquet export
The export job SHALL write `item_list_id`, `position`, `event_group_id`, `transaction_id`, `currency`, and `value` to the tracking Parquet file.

#### Scenario: Exported file has ecommerce columns
- **WHEN** an export cycle completes after a purchase event with `transaction_id=o-1`, `currency=VND`, `value=500000` is stored
- **THEN** the Parquet file has the 6 columns and the row holds those values
- **VERIFIED BY**: `contexts/analytics/analytics/internal/export/export_test.go` TestExport_ExportedFileHasEcommerceColumns

#### Scenario: Failed export keeps previous file
- **WHEN** the export query fails
- **THEN** the previous Parquet file remains unchanged and readable
- **VERIFIED BY**: `contexts/analytics/analytics/internal/export/export_test.go` TestExport_FailedExportKeepsPreviousFile

### Requirement: Tolerant consumers and purchase dedupe
Featurestore and recsys SHALL read the ecommerce columns only when present, SHALL read legacy Parquet without them, and SHALL count at most one purchase interaction per (buyer, listing, `transaction_id`); a multi-item order counts each listing once.

#### Scenario: Legacy Parquet without new columns
- **WHEN** featurestore or recsys loads a Parquet file lacking the ecommerce columns
- **THEN** loading succeeds and features equal those computed before this change
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` test_legacy_parquet_without_new_columns_loads_and_features_unchanged; `contexts/ai/recsys/tests/test_dataset.py` test_legacy_dataset_without_new_columns_resolves; `contexts/ai/recsys/tests/test_interactions_spark.py` test_dataset_triples_legacy_columns_only_is_unchanged

#### Scenario: New columns consumed when present
- **WHEN** the Parquet file contains `item_list_id` and `position`
- **THEN** the loaded frame exposes both columns to feature code
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` test_new_columns_consumed_when_present; `contexts/ai/recsys/tests/test_interactions_spark.py` test_dataset_triples_tolerates_new_columns_present

#### Scenario: Duplicate purchase counted once
- **WHEN** 3 `purchase` rows share `transaction_id=o-1` for one buyer and one listing
- **THEN** the buyer has 1 purchase interaction for that listing
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` test_duplicate_purchase_counted_once

#### Scenario: Purchase without transaction id is not merged
- **WHEN** 2 `purchase` rows have an empty `transaction_id`
- **THEN** both rows are kept and no row is dropped by dedupe
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` test_purchase_without_transaction_id_is_not_merged

### Requirement: Revenue source of truth
The system SHALL NOT derive revenue from `tracking_events`; `order_facts` SHALL remain the sole revenue source.

#### Scenario: Tracking value excluded from revenue
- **WHEN** a `purchase` tracking event carries `value=999999` and the order's `order_facts` total is 500000
- **THEN** every revenue query reports 500000 for that order
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/revenue_guard_test.go` TestRevenueGuard (subtests "Tracking value excluded from revenue/*")

#### Scenario: Tracking purchase without order not counted as revenue
- **WHEN** a `purchase` tracking event exists for a `transaction_id` with no `order_facts` row
- **THEN** revenue for that transaction is 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/revenue_guard_test.go` TestRevenueGuard (subtest "Tracking purchase without order not counted as revenue")

### Requirement: No personal data in telemetry
Telemetry payloads SHALL NOT contain email, phone, name, or address.

#### Scenario: Payload keys limited to schema
- **WHEN** a purchase dispatch is captured from `dataLayer` and the beacon body
- **THEN** neither contains a key or value matching email, phone, or name of the buyer
- **VERIFIED BY**: `apps/buyer/src/features/tracking/listImpressions.test.tsx` `keep the buyer's email, phone and name out of the dataLayer and beacons`

#### Scenario: Oversized properties rejected
- **WHEN** a beacon has more than 20 property keys
- **THEN** the gateway drops that event and does not publish it
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_integrity_test.go` TestTrackBounds (cases "20 props" accepted, "21 props" dropped)

### Requirement: The edge stamps consent from the cookie and never from the body
`POST /api/track` SHALL parse the `agora_consent` cookie of the request and SHALL set `TrackingEvent.consent` on every published event to a `ConsentState{analytics, marketing, personalization, version}` derived only from that cookie; SHALL NOT read consent from the beacon body or any other header. A missing, malformed (including missing or non-numeric `ts`, non-0/1 flag, oversized over 256 bytes), duplicate-keyed, or unknown-version cookie SHALL yield `version=0` and all flags false, and SHALL NOT cause the request to fail.

#### Scenario: Valid cookie is stamped on each event
- **WHEN** a batch of 3 beacons arrives with `Cookie: agora_consent=v=1&a=1&m=0&p=1&ts=1760000000`
- **THEN** the 3 published events each carry `consent` with analytics true, marketing false, personalization true, version 1
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_ValidCookieIsStampedOnEachEvent"

#### Scenario: Rejected buyer is flagged personalization-denied
- **WHEN** a beacon arrives with `Cookie: agora_consent=v=1&a=0&m=0&p=0&ts=1760000000`
- **THEN** the response is 202, the event is published and carries `consent.personalization=false` and `consent.version=1`
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` `TestConsentStamp_RejectedBuyerIsFlaggedPersonalizationDenied`, `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `Reject all writes v=1&a=0&m=0&p=0`

#### Scenario: Body consent is ignored
- **WHEN** a beacon body contains `"consent":{"personalization":true}` and the cookie has `p=0`
- **THEN** the published event has `consent.personalization=false`
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` `TestConsentStamp_BodyConsentIsIgnored`

#### Scenario: No cookie stamps version 0
- **WHEN** a beacon arrives with no `agora_consent` cookie
- **THEN** the response is 202 and the event carries `consent.version=0` with analytics, marketing and personalization false
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` `TestConsentStamp_NoCookieStampsVersion0`

#### Scenario: Non-0/1 flag degrades to denied
- **WHEN** a beacon arrives with `Cookie: agora_consent=v=1&a=1&m=1&p=7&ts=1760000000`
- **THEN** the event is published with `consent.version=0` and all flags false and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_Non01FlagDegradesToDenied"

#### Scenario: Unknown version degrades to denied
- **WHEN** a beacon arrives with `Cookie: agora_consent=v=9&a=1&m=1&p=1&ts=1760000000`
- **THEN** the event is published with `consent.version=0` and all flags false and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_UnknownVersionDegradesToDenied"

#### Scenario: Duplicate key degrades to denied
- **WHEN** a beacon arrives with `Cookie: agora_consent=a=1&a=0&v=1&m=0&p=0&ts=1760000000`
- **THEN** the event is published with `consent.version=0` and all flags false and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_DuplicateKeyDegradesToDenied"

#### Scenario: Non-numeric ts degrades to denied
- **WHEN** a beacon arrives with `Cookie: agora_consent=v=1&a=1&m=1&p=1&ts=x`
- **THEN** the event is published with `consent.version=0` and all flags false and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_NonNumericTsDegradesToDenied"

#### Scenario: Missing ts degrades to denied
- **WHEN** a beacon arrives with `Cookie: agora_consent=v=1&a=1&m=1&p=1`
- **THEN** the event is published with `consent.version=0` and all flags false and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_MissingTsDegradesToDenied"

#### Scenario: Oversized cookie degrades to denied
- **WHEN** the `agora_consent` value is 257 bytes (otherwise valid)
- **THEN** the event is published with `consent.version=0` and all flags false and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_OversizedCookieDegradesToDenied"

#### Scenario: Cookie of exactly 256 bytes is accepted
- **WHEN** the `agora_consent` value is a valid `v=1` cookie padded with an extra unknown key to exactly 256 bytes
- **THEN** the event carries the flags from the cookie with `consent.version=1`
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_CookieOfExactly256BytesIsAccepted"

#### Scenario: Consent header does not stand in for the cookie
- **WHEN** the request has header `X-Consent: v=1&a=1&m=1&p=1&ts=1` and no cookie
- **THEN** the event carries `consent.version=0` with all flags false
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentStamp_ConsentHeaderDoesNotStandInForCookie"

#### Scenario: Stamping adds no latency beyond budget
- **WHEN** the existing handler benchmark (N=1000 batches of 100 events) runs with a valid consent cookie
- **THEN** p99 stays under 50 ms
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_boundary_test.go` "TestConsentStamp_StampingAddsNoLatencyBeyondBudget"

### Requirement: The edge copies the GA client id only under analytics consent
The edge SHALL copy the beacon's `gaClientId` into `TrackingEvent.ga_client_id` (client-id part only, no `GA1.1.` prefix) only WHEN the stamped consent has `analytics=true` and the value is at most 64 characters, and SHALL otherwise leave `ga_client_id` empty and still publish the event and return 202.

#### Scenario: Client id is copied under analytics consent
- **WHEN** a beacon with body `"gaClientId":"123.456"` arrives with `Cookie: agora_consent=v=1&a=1&m=0&p=0&ts=1760000000`
- **THEN** the published event has `ga_client_id="123.456"` and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go`

#### Scenario: Client id is blank without analytics consent
- **WHEN** a beacon with body `"gaClientId":"123.456"` arrives with `a=0` in the cookie, or with no `agora_consent` cookie
- **THEN** the published event has `ga_client_id=""`, is still published and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go`

#### Scenario: Over-long client id is blanked
- **WHEN** a beacon with a 65-character `gaClientId` arrives with `a=1` in the cookie (a 64-character value is copied unchanged)
- **THEN** the published event has `ga_client_id=""`, is still published and the response is 202
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go`

### Requirement: Tracking events are deleted after 13 months

The `analytics` consumer process SHALL delete every `tracking_events` row whose `occurred_at` is older than `TRACKING_RETENTION_MONTHS` calendar months (default 13, by the UTC clock; when the target month has no such day, the cutoff is its last day), once at start and then every 24 hours. It SHALL refuse to start when the setting is not above 0. The deletion SHALL run in the process that holds the DuckDB file, in one transaction with the deletion of old GA4 sessions (capability `ga4-export-import`), and SHALL NOT change `order_facts`, `engagement_facts`, `listing_sellers` or `erased_users`. A failed deletion SHALL be logged and tried again at the next run, without stopping the consumers. Each run SHALL log how many rows it deleted, without an id. The Parquet export rewrites whole files, so the next successful export after a deletion SHALL NOT hold the deleted rows.

#### Scenario: An event past the retention period leaves the table and the next export
- **WHEN** the warehouse holds a tracking event that is 13 months and 1 day old and one that is 12 months old, the retention job runs and the next export is written
- **THEN** the table and `tracking_events.parquet` hold only the event of 12 months
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingDeletesOldEventsFromTableAndExport`

#### Scenario: The cutoff at a month end stays in the target month
- **WHEN** the retention job runs on 31 March 2027, and on 31 March 2025, with a period of 13 months
- **THEN** the cutoff is 28 February 2026, and 29 February 2024, at the same time of day
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/retention_test.go` `TestRetentionCutoffStaysInTheTargetMonth`

#### Scenario: Business facts are not touched by the retention job
- **WHEN** the retention job runs on a warehouse with an order fact and an engagement fact that are 14 months old
- **THEN** both rows are unchanged
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingKeepsBusinessFacts`

#### Scenario: The consumer deletes old events when it starts
- **WHEN** the consumer starts on a DuckDB file that holds a tracking event and a GA4 session that are 14 months old, and Kafka is unreachable
- **THEN** both rows are deleted and a later export does not hold the event
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/retention_test.go` `TestConsumerDeletesOldTrackingDataAtStart`

#### Scenario: A failed deletion changes nothing
- **WHEN** the deletion of the GA4 sessions fails after the tracking events were deleted in the same run
- **THEN** the run returns an error and every tracking event is still in the table
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingRollsBackAsAWhole`

#### Scenario: The retention period must be above 0
- **WHEN** the settings are loaded without `TRACKING_RETENTION_MONTHS`, then with `0`, then with `-1`
- **THEN** the first load gives 13 and the other two fail with an error naming the key
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config/retention_test.go` `TestTrackingRetentionMonths`

### Requirement: The warehouse is one DuckDB file

The `analytics` consumer SHALL store tracking events and facts in the DuckDB file at `DUCKDB_PATH` and in no other warehouse. No setting SHALL select another warehouse. The process that writes the file SHALL always answer the query RPCs of `AnalyticsQueryService` and SHALL always run the listing, engagement and erasure consumers.

#### Scenario: The removed driver settings have no effect
- **WHEN** `config.Load` runs with `WAREHOUSE_DRIVER` set to `bigquery` or to an unknown name, and with `BIGQUERY_DATASET` and `BIGQUERY_TABLE` set
- **THEN** it succeeds and returns the same settings as without them
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config/config_test.go` `TestRemovedWarehouseDriverSettingsAreIgnored`

#### Scenario: The query service is served whatever the removed driver setting says
- **WHEN** the consumer starts with a leftover `WAREHOUSE_DRIVER=bigquery` and an anonymous caller asks for `GetSellerFunnel`
- **THEN** the call returns `Unauthenticated`, not `Unimplemented`, and the overall health status is SERVING
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/run_test.go` `TestQueryServiceIsServedWhateverTheRemovedDriverSays`

### Requirement: Idempotent DuckDB evolution and GA4 view
The DuckDB writer SHALL add the new tracking columns with `ADD COLUMN IF NOT EXISTS` on startup, SHALL take its columns from `warehouse.Schema`, and SHALL expose a `ga4_events` view with the GA4 names of the events and columns.

#### Scenario: DuckDB migrates a legacy database
- **WHEN** the worker opens a database whose `tracking_events` lacks the new columns, twice in a row
- **THEN** both opens succeed, every new column exists once, and prior rows are preserved with NULL in the new columns
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` TestOpenMigratesLegacyTrackingColumns_DuckDBMigratesALegacyDatabase

#### Scenario: A failed schema statement stops the start
- **WHEN** DuckDB refuses a `CREATE` or `ALTER` statement at start
- **THEN** opening the warehouse fails with an error that names the statement and no later statement runs
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/schema_test.go` `TestEnsureSchema_StopsAtTheFailingStatementAndNamesIt`

#### Scenario: Schema parity
- **WHEN** the start statements of the DuckDB writer are compared with `warehouse.Schema`, and the columns of `ga4_events` are read
- **THEN** there is one column statement per schema column in the same order, and the view names `position` as `index` and `event_type` as `event_name`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/schema_test.go` `TestEnsureSchema_RunsTablesThenMigrationsThenViews`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/ga4_test.go` `TestGA4EventsViewUsesGA4ColumnNames`

#### Scenario: Funnel purchases count distinct transaction ids
- **WHEN** `GetSellerFunnel` runs for a seller with 3 `purchase` events sharing `transaction_id=o-1` and 1 `purchase` with `transaction_id=o-2`
- **THEN** the response has `purchases=2`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/service_test.go` TestGetSellerFunnel_CheckoutPurchase (case "Funnel purchases count distinct transaction ids")

#### Scenario: Funnel projects checkout and purchase
- **WHEN** `GetSellerFunnel` runs for a seller with 2 `begin_checkout` and 1 `purchase` events
- **THEN** the response has `begin_checkouts=2` and `purchases=1`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/service_test.go` TestGetSellerFunnel_CheckoutPurchase (case "Funnel projects checkout and purchase")

### Requirement: The exported assistant card events are a contract

`analytics` SHALL keep `internal/export/testdata/assistant_cards.parquet`, a `tracking_events.parquet` written by its own export from impressions and clicks of assistant cards. Its columns and rows, except `ingested_at`, SHALL equal a fresh export of the same events, so a change of the export fails a test until the file is written again and `eval`, which reads the file in its own test, is checked against it. The erasure of a user SHALL cover their card clicks like every other tracking row.

#### Scenario: The exported assistant cards equal the contract file
- **WHEN** the impressions and clicks of the contract are decoded, stored and exported, with one click delivered twice
- **THEN** the export has the columns and rows of the contract file, and the click delivered twice is there once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/export/assistant_cards_contract_test.go` `TestAssistantCardsAreExportedAsEvalReadsThem`

#### Scenario: An erased buyer leaves the exported card clicks
- **WHEN** a buyer with a card click is erased and a late click of the same buyer arrives
- **THEN** the next export holds both clicks without the user id, session id and visitor id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/export/assistant_cards_contract_test.go` `TestAnErasedBuyerLeavesTheExportedCardClicks`

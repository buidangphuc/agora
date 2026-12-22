## Why

The 2026-12-18 review of the engagement-side services was verified against the code (W4 to W8 of the verification report). These defects are confirmed:

- team-engagement `UpdateDispute` is an unguarded `UPDATE ... WHERE id = $5`. An admin who read INVESTIGATING can overwrite a dispute another admin just resolved: it reopens with ruling UNSPECIFIED after `DisputeResolved` was published, and a later resolve publishes a second `DisputeResolved`. The resolving path already compares on the previous status.
- `ListQuestionsByListing` ignores the request cursor, hardcodes page 1 and returns no `next_cursor`, so questions after the first 100 are unreachable.
- Erasure (`erase_pg.go`) has no `disputes` step: `claimant_id`, `defendant_id`, the claimant's free-text `reason` and `evidence_urls` of an erased user stay for good.
- team-referral erasure deletes `referral_codes`, but `lockCode` (used by order completion, return and the sweeper) returns `ErrCodeNotFound` for a referrer without a code. The sweeper logs "referral sweep failed" on every tick for that referrer's PENDING rewards, which stay PENDING forever, and the consumer retries `OrderCompleted` and `ReturnRequested` and dead-letters them.
- team-chat `GetOrCreateThread` accepts any string as `seller_id` and any `listing_id`; `seller_id` is stamped into `ChatMessage`, so consumers treat an arbitrary user as a seller. `SendMessage` has no content size cap in the service (the edge caps a request at 16384 bytes, direct gRPC callers at 4 MiB).
- team-analytics' GA4 relay sends first and writes the ledger after a 2xx. When `MarkSent` fails the record is retried and the purchase is sent again, so a ledger outage duplicates purchases; the buyer id to GA client id map survives `UserErased` for up to 30 days.
- team-sharing accepts any `target_type`, any length of `target_id` and any `utm` map, and interpolates `target_type` and `target_id` into the stored OG text; `share_links.created_by` is never erased and the service has no Kafka consumer.

initiative: review-fixes-2026-12-18 (no `plans/` folder; decisions in the coordinator scratchpad)

Decisions by the user (2026-12-18, not reopened here): D6 erasure covers `disputes`; D7 erasing a referrer voids that referrer's PENDING rewards in the erasure transaction; D8 a chat thread must carry a `listing_id` and the seller must be the listing owner, checked against team-domain; D9 the GA4 relay claims in the ledger before sending.

## What Changes

- team-engagement: `UpdateDispute` becomes a compare-and-set on the status the service read and returns `ErrDisputeNotInState` (mapped to `FAILED_PRECONDITION` as for resolution). `ListQuestionsByListing` reads `page.cursor` (decimal row offset, like `ListReviews`) and returns `next_cursor`. `Erase` gains a disputes step: the erased user's id becomes `erased` and, for a claimant, `reason` is blanked and `evidence_urls` emptied; row, status, resolution and ruling stay.
- team-referral: `EraseUser` also sets the user's `PENDING` rewards (as referrer) to `VOID` in the same transaction, before deleting the code. Order completion and return treat a referrer with no code row as erased and change nothing; the sweeper voids a PENDING reward whose referrer has no code row (rows left by erasures that ran before this change). No consumer error and no sweeper error remains.
- team-chat: `GetOrCreateThread` requires `listing_id`, asks team-domain `ListingService.GetListing` for the listing and accepts only `listing.seller_id` as the seller. New upstream client chat to domain behind `UPSTREAM_DOMAIN_ADDR`. `SendMessage` refuses content over 4000 runes.
- team-analytics: the relay ledger gains a claim step. A stuck claim is counted and logged. The relay process gets its own `identity.events` consumer that deletes the erased user's identity map row.
- team-sharing: `CreateShareLink` validates `target_type` against `listing`, `shop`, `seller`, `referral` and caps `target_id` and `utm`. New `identity.events` consumer blanks `created_by` on `UserErased` (own consumer group, DLQ `identity.events.sharing.dlq`, Kafka and log-key settings).
- team-frontend: the shop storefront shows the chat button only when it has a listing id to send.
- platform-e2e: the one chat step that calls `GetOrCreateThread` without a listing is repaired.
- Wiring: compose and gitops get the new upstream address, the Kafka settings, the new topic and the relay consumer keys.
- Spec deltas: `dispute-escalation` (MODIFIED 1), `engagement-user-erasure` (ADDED 1), `engagement-sdk-runtime` (MODIFIED 1), `referral-user-erasure` (MODIFIED 1), `referral-service` (ADDED 1), `chat-service` (ADDED 2, MODIFIED 2: the participant requirement and the configuration requirement, which gains the required `UPSTREAM_DOMAIN_ADDR`), `ga4-purchase-relay` (MODIFIED 2, ADDED 1), `analytics-warehouse-erasure` (ADDED 1), `sharing-service` (MODIFIED 2, ADDED 2).
- No proto change: `GetOrCreateThreadRequest.listing_id` (field 2) and `ListingService.GetListing` already exist. `team-sharing/proto` only gains vendored copies of two existing files, `platform/identity/v1/identity.proto` and `platform/events/v1/events.proto` (packet 0).

## Defaults chosen

Each follows an existing convention; flip at review.

| Fork | Choice | Why |
|---|---|---|
| `UpdateDispute` guard | `status = prev` (the status the service read); a concurrent note update also conflicts | same compare-and-set as `ResolveWithEvent`; the existing spec already says the status change is a compare-and-set |
| Dispute guard failure code | `ErrDisputeNotInState`, `FAILED_PRECONDITION` | already mapped in the RPC error table |
| `ListQuestionsByListing` cursor | decimal row-offset string, `next_cursor` empty on the last page, malformed or negative cursor is `InvalidArgument` `invalid page cursor` | the `ListReviews` pattern in the same file |
| Question service signature | the QA service method takes an offset instead of a page number | the cursor is an offset; page-size changes between calls cannot skip rows |
| Dispute erasure: which rows | claimant side: `claimant_id` to `erased`, `reason` to empty, `evidence_urls` to empty; defendant side: `defendant_id` to `erased` only; any status | the claimant wrote the free text, the defendant wrote none; `resolution` is the admin's text and stays; `erased` is `erasedAuthorID` already used for reviews |
| Referral void status | reuse `VOID`; the referral row keeps its status | `referral_rewards_status_check` already allows it and VOID is terminal; no migration; the referral row is retained by the existing requirement |
| Referrer without a code row elsewhere | `OrderCompleted` and `ReturnRequested` record the event and change nothing; the sweeper voids a PENDING reward of such a referrer | a missing code row can only mean the referrer was erased; stops the retry then dead-letter loop |
| Chat: caller of `GetListing` | team-chat forwards the buyer principal (listing read allows anonymous and the buyer); an unpublished listing is `NotFound` for the buyer, so no thread opens on it | follows team-order's `GetListing` read; no service principal needed |
| Chat error codes | empty `listing_id` or a seller that is not the owner: `InvalidArgument`; unknown or unpublished listing: `NotFound`; domain unreachable: `Unavailable` | `InvalidArgument` for a bad field and the domain's own `NotFound` pass through |
| Chat: existing threads | threads created before this change (some with empty `listing_id`) stay readable and sendable; only `GetOrCreateThread` is stricter | participants are unchanged |
| Chat message cap | 4000 runes on `content`, `InvalidArgument` `content too long`; `payload` not capped in the service | 4000 runes of Vietnamese text is at most 16000 bytes, below the edge's 16384-byte request cap; the edge bounds `payload` |
| Chat readiness | domain client is lazy; readiness stays Postgres only | the existing chat readiness requirement |
| GA4 claim semantics | `Claim` inserts the ledger row `claimed` before sending; a row in any state blocks a send; 2xx marks it `sent`; a definite send failure (4xx, retries exhausted, which dead-letters) deletes the claim so a DLQ redrive can send | keeps "never send for an order id already in the ledger"; only a crash between claim and 2xx leaves a stuck claim, which the metric surfaces |
| Stuck claim threshold | a `claimed` row older than 5 minutes (one record blocks at most 40 s plus the 25 s budget) | well above the longest legitimate attempt |
| Stuck claim metric | gauge `ga4_relay_stuck_claims` set on each purge tick plus `ga4_relay_skipped_total{reason="claimed"}` when a redelivery meets a claim; WARN log without order id | the relay's metrics are in-process accessors today; same surface |
| Relay erasure consumer | the relay process consumes `identity.events` in its own group `GA4_RELAY_ERASURE_CONSUMER_GROUP` (`team-analytics.ga4-relay-erasure`) with DLQ `GA4_RELAY_ERASURE_DLQ_TOPIC` (`identity.events.analytics-relay.dlq`), reusing `events.NewErasureHandler` over the mapping store | the map lives in the relay's own DuckDB file (`ga4-relay.duckdb`), not the warehouse writer's, so the existing erasure consumer cannot reach it |
| Sharing: type allow-list | `listing`, `shop`, `seller`, `referral`, matched exactly | the four types the frontend short-link route handles |
| Sharing: caps | `target_id` 128 runes; `utm` at most 10 keys, key 32 runes, value 128 runes; over a cap or unknown type is `InvalidArgument` | the collector's id cap is 128; the frontend sends 2 utm keys |
| Sharing: erasure effect | blank `created_by`, keep the links | links are public artifacts and the spec says created_by `''` for anonymous |
| Sharing: no dedupe table | none | blanking is idempotent by user id, like the chat, engagement and referral erasure consumers (none of them has a dedupe table) |
| Sharing: DLQ and settings | DLQ `identity.events.sharing.dlq`; settings `Kafka` group, `IDENTITY_EVENTS_TOPIC` (`identity.events`), `KAFKA_ERASURE_CONSUMER_GROUP` (`team-sharing-erasure`), `LOG_KEY_FP_SECRET` (optional) | the same keys and shape as team-chat |
| Compose wiring | one wiring packet owns `docker-compose.services.yaml` and the gitops apps, running after the service packets | the `redpanda-init` topic line is shared by two services |

## Non-goals and out of scope

- `/internal/ga4import` authentication (the spec says cluster-only), the DuckDB dedupe scan, referral reversal after release (spec-mandated), anonymous share links (spec-mandated).
- Erasing a referee from `referral_rewards` rows is unchanged.
- A late `analytics.events` beacon of an already erased buyer can recreate an identity-map row; not addressed here (the warehouse re-keys late events by tombstone, the relay has none).
- SSE `chat:*` room authorization (gateway side finding).

## Impact

- Repos: `team-engagement`, `team-referral`, `team-chat`, `team-analytics`, `team-sharing`, `team-frontend` (one component), `platform-e2e` (one step), `docker-compose.services.yaml` and `platform-gitops/argocd/apps/`.
- Behaviour change to watch: a chat button on a shop with no listing disappears; a buyer cannot open a thread against a draft listing; share links for any other target type are refused (the e2e suite and the frontends only use `listing` and `referral`).
- Deploy order: team-chat's domain address must be set before the new image runs (it is required). team-sharing needs Kafka brokers and the `identity.events.sharing.dlq` topic before it starts.
- Existing tests that change: `TestMappingExpiresAfter30Days` keeps its meaning; the relay tests that expect a retry after a failed send now expect the claim to be deleted first; `TestChatHandler_GetOrCreateThread` and `TestGetOrCreateThreadRejectsEmptyAndSelfSeller` need a listing and a fake owner lookup.

## Non-functional requirements

- Latency: `GetOrCreateThread` adds one domain read bounded by the SDK's fixed 2 s upstream timeout (p95 under 100 ms in the local stack); question paging is one indexed query as today; the claim is one ledger insert before the existing send.
- Availability: a domain outage makes only `GetOrCreateThread` fail (`Unavailable`); sending and reading in existing threads are unaffected. A referrer's erasure no longer produces recurring sweeper failures.
- Limits: chat content 4000 runes; share `target_id` 128 runes, 10 utm keys; stuck claim age 5 min; erasure transactions stay within the existing 5 s bound.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| `disputes.claimant_id`, `defendant_id` | Personal (user id) | Identify the parties of a dispute | Contract; erasure on request | Replaced by `erased` on `UserErased`; the case row stays for the counterparty and the ruling |
| `disputes.reason`, `evidence_urls` (claimant) | Personal, free text | State the claim | Contract; erasure on request | Blanked on `UserErased` of the claimant |
| `referral_rewards` of an erased referrer | Personal (ids, amounts) | Ledger | Legal obligation (ledger kept); no payout after erasure | PENDING rows become VOID, ids and amounts kept |
| `chat_threads.listing_id`, `seller_id` | Pseudonymous | Route a buyer to the listing's seller | Contract | Unchanged; seller id is now the listing owner |
| `ga4_relay_sent` rows (`order_id`, state, claim time) | Order identifier, not a user id | Prevent duplicate purchases | Legitimate interest | Existing 90 days; claimed rows share it |
| `ga4_relay_client_map` (buyer id, GA client id) | Personal | Relay a purchase under the browser's client id | Analytics consent | 30 days, deleted on denied consent and now on `UserErased` |
| `share_links.created_by` | Personal (user id) | Attribute a link to its creator | Legitimate interest | Blanked on `UserErased`; links stay |

## Threat model

- Assets: the seller identity stamped into chat events, dispute rulings and their downstream effects, referral payouts, GA4 purchase counts, share-link integrity.
- Abuse cases: a user naming an arbitrary id as seller; an admin race reopening a resolved dispute; an erased referrer leaving unpayable rewards that block processing; a ledger outage duplicating purchases; an anonymous caller storing arbitrary text in share links; personal data lingering after `UserErased`.
- Authz rule: unchanged for every RPC. The new rule is data-based: a chat thread's seller must equal the listing owner returned by team-domain. Erasure runs only from `identity.events` (own consumer group, DLQ on poison, no raw user id in logs).

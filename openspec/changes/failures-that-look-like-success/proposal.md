## Why

Three failures are reported as something else (plan `plans/agora-next/plan.md`, A8):

- D2: when Redis fails, team-ai logs the cache key of the read, which holds the raw user id. A failed read of the serving
  pointer also counts as "no pointer", so for 5 s requests use the legacy keys and the alias collection.
- Bug 9: team-eval acknowledges an erasure event it cannot read. The user's eval data stays and nothing is left to replay.
- Bug 10: the search indexer retries an invalid stock, sales or rating event for its 25 s retry budget. It can never
  succeed, and it blocks its partition meanwhile.

## What Changes

- team-ai keeps the last known generation when the pointer cannot be read, and logs the key kind and error type only. An
  outage that leaves nothing to serve still reports `serving-fallback`.
- team-eval decodes the event with the generated types and returns a permanent error on malformed input, so it is parked
  on `identity.events.team-eval.dlq`. `eval_erasure_malformed_total` still counts it. The capability `eval-service-ops`
  is not archived yet, so scenario EO-14 is updated in the open change `eval-labeling-service`.
  That change is locked: the edit waits for human re-approval, and its digest in `LOCK.md` stays unchanged until then.
  The dead-letter topic did not exist; compose and gitops now create it, with 7-day retention in gitops.
- team-search parks an event with a negative count or stock, a rating outside 0 to 5, or a missing `changed_at` or
  `occurred_at` at once. This reverses the documented retry. The deltas also name the topic the indexer really uses,
  `search-indexer.<topic>.dlq`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `recsys-generations`: an unreadable pointer keeps the last known generation.
- `recs-serving-safeguards`: the outage label after a known generation; no key or user id in cache logs.
- `search-bestseller-rating`, `search-stock-read-model`, `search-service-runtime`: malformed events are parked without retry.

## Impact

- `team-ai/app/modules/business/recommendation`, `contexts/ai/eval/internal/erasure`, `contexts/ai/eval/proto/platform/events`,
  `contexts/catalog/search/internal/events`, and the FEATURES and README of the three units.
- `docker-compose.services.yaml` and `platform-gitops/platform/infra/redpanda.yaml`: one new dead-letter topic.
- No contract, migration or service setting change.

## Non-goals

The platform-recsys and platform-featurestore parts of A8; replaying parked records (`dlq-redrive` exists).

## Non-functional requirements

- An invalid projection event is handled once and holds its partition for no retry delay.
- With the pointer unreadable, team-ai still tries it at most once every 5 seconds.

## Data classification

- User id: removed from the team-ai cache logs. The team-eval dead-letter topic can now hold a malformed erasure event,
  which may carry a user id; it already receives erasure events that fail in the store.

## Threat model

- Assets: buyers' eval data awaiting erasure; user ids in logs.
- Abuse case: a flood of malformed events fills a dead-letter topic -> producers are internal services only.
- Authz rule: unchanged; no RPC is added or changed.

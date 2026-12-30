## Why

A listing indexed while the AI service is down is stored with `tags_pending = true`. Nothing classifies it again until its
next event, so the tag filters and the classified variant filters miss it, possibly for ever.

## What Changes

- The search indexer runs a sweep every `TAG_SWEEP_INTERVAL` (default 1 minute). It pages through the live documents with
  `tags_pending = true`, classifies the same fields as the event path and writes the tags, their names, the classified
  attributes of each stored variant and `tags_pending = false`.
- The write carries the `_seq_no` and `_primary_term` of the read, so an event, a stock change or a delete in between
  always wins and the next sweep tries again.
- A sweep stops after 5 failures in a row and the next one continues behind them.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `tag-taxonomy-enrichment`: pending tags are healed without a new event.
- `search-service-runtime`: the indexer runs the tag sweep on its own interval.

## Impact

`contexts/catalog/search`: `internal/tagsweep` (new), `internal/index`, `internal/app`, `internal/config`. One optional
setting. No proto change, no mapping change, no replay. Rollback is a code revert; healed documents stay valid.

## Non-goals

Classifying listings again after a change of the taxonomy; a shared framework for both sweeps; a call to the listing service.

## Non-functional requirements

- A page holds at most 100 documents, and one listing is classified at a time.
- During an outage a sweep makes at most 5 calls, each bounded by the 2 second timeout of the event path.

## Data classification

No new data. The log line holds counts only: no listing text, and not the error of the AI service, which can echo it.

## Threat model

No new input, caller or permission. The indexer already reads and writes the index and calls `ClassifyTags` as the service
principal `service-search` with the scope `ai.classify`.

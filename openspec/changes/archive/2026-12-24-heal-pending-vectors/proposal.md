## Why

A listing indexed while the model server is down is stored with `vector_pending = true`. Nothing embeds it again until
its next event, so semantic search misses it, possibly for ever.

## What Changes

- The search indexer runs a sweep every `VECTOR_SWEEP_INTERVAL` (default 1 minute). It pages through the live documents
  with `vector_pending = true`, embeds the same text as the event path and writes `embedding` and
  `vector_pending = false`.
- The write carries the `_seq_no` and `_primary_term` of the read, so an event or a delete in between always wins.
- A sweep stops after 5 failures in a row and the next one continues behind them.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `search-retrieval`: pending vectors are healed without a new event.

## Impact

`contexts/catalog/search`: `internal/vectorsweep` (new), `internal/index`, `internal/app`, `internal/config`. One optional
setting. No proto change, no mapping change, no replay. Rollback is a code revert; healed documents stay valid.

## Non-goals

Healing `tags_pending`; embedding documents again after a change of the model.

## Non-functional requirements

- A page holds at most 100 documents, and one text is embedded at a time.
- During an outage a sweep makes at most 5 embedding calls, each bounded by the timeout of the event path.

## Data classification

No new data. The log line holds counts only: no listing text, and not the error of the model server, which can echo it.

## Threat model

No new input, caller or permission. The indexer already reads and writes the index and calls the model server.

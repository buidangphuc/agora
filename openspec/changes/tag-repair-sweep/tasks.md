## 1. Code

- [x] 1.1 Red tests: the sweep on a fake store, and on a real OpenSearch the outage, a concurrent event, a stock change and a tombstone
- [x] 1.2 `index`: read a page of documents with pending tags, write tags and variants under `_seq_no` and `_primary_term`
- [x] 1.3 `tagsweep`, its setting and its ticker in the indexer
- [x] 1.4 README, architecture docs and FEATURES.yaml

## 2. Verification

- [ ] 2.1 `go vet` and `go test` of the touched packages green with a real OpenSearch, 0 skipped
- [x] 2.2 `openspec validate tag-repair-sweep --strict` and `spec_sync.py tag-repair-sweep --strict`

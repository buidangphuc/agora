## 1. Code

- [x] 1.1 Red tests: the sweep on a fake store, and on a real OpenSearch the outage, a concurrent event, a tombstone and two replicas
- [x] 1.2 `index`: read a page of pending documents, write a vector under `_seq_no` and `_primary_term`
- [x] 1.3 `vectorsweep`, its setting and its ticker in the indexer
- [x] 1.4 README and FEATURES.yaml

## 2. Verification

- [x] 2.1 `gofmt`, `go vet ./...` and `go test ./...` green in `contexts/catalog/search` with a real OpenSearch, 0 skipped
- [x] 2.2 `openspec validate heal-pending-vectors --strict` and `spec_sync.py heal-pending-vectors --strict`

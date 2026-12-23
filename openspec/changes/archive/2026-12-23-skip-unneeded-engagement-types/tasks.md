## 1. Code

- [x] 1.1 Red test: `ListingRatingChanged`, `DisputeResolved` and an unknown type return nil and write no row
- [x] 1.2 Skip a type without a fact in the engagement handler
- [x] 1.3 README and FEATURES.yaml

## 2. Verification

- [x] 2.1 `gofmt`, `go vet ./...` and `go test ./...` green in `contexts/analytics/analytics`
- [x] 2.2 `openspec validate skip-unneeded-engagement-types --strict` and `spec_sync.py skip-unneeded-engagement-types --strict`

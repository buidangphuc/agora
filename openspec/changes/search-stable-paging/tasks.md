## 1. Hybrid paging

- [x] 1.1 Red tests: joined hybrid pages hold every listing once, best first
- [x] 1.2 Each leg reads the whole fusion window

## 2. Price sort

- [x] 2.1 Red tests: the sort body names the id, and pages of one price stay complete while listings are updated
- [x] 2.2 Listing id as the second key of both price sorts

## 3. Hybrid total and payload

- [x] 3.1 Red tests: every page that the first total promises holds listings, and no leg asks for the embedding
- [x] 3.2 Total, facets and pages stop at the window when the lexical matches fit in it; both legs exclude the embedding

## 4. Verification

- [x] 4.1 FEATURES.yaml entries, README, `openspec validate --strict`, `spec_sync.py --strict`

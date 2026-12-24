## 1. E2e track

- [x] 1.1 `frontend/discovery_ui.feature`: a new product has a card in the home feed

## 2. Contract, listing and gateway

- [x] 2.1 Red tests: RPC set of the contract, batch read, order and cursor of the list, index, forwarder
- [x] 2.2 `BatchGetListings` in `contracts`
- [x] 2.3 Batch read in `listing`
- [x] 2.4 Newest-first list, cursor and migration 0002
- [x] 2.5 Forwarder in `gateway`
- [x] 2.6 READMEs and FEATURES.yaml

## 3. Web

- [x] 3.1 Red tests: `getListings`, one call per screen, order of the home page, template
- [x] 3.2 `getListings` in `buyer` and `seller`
- [x] 3.3 Buyer screens: search, recommendations, favourites, shop, notifications, sponsored slots, recently viewed
- [x] 3.4 Seller screens: ads, shop, marketing
- [x] 3.5 Home page order and feed title
- [x] 3.6 Template search and gaps G2 and G7
- [x] 3.7 FEATURES.yaml

## 4. Verification

- [ ] 4.1 `proto`, `go`, `web` and `tdd` jobs of the gate green
- [ ] 4.2 `openspec validate listing-batch-read --strict` and `spec_sync.py listing-batch-read --strict`
- [ ] 4.3 e2e scenario green against a stack

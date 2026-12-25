## 1. End to end steps

- [x] 1.1 Steps and API helpers send options instead of names; the scenarios still collect

## 2. Contract

- [x] 2.1 Red test and `contracts/variant-options`: the list, its Go loader and its checks
- [x] 2.2 Red test and `VariantOption`, `VariantOptionGroup`, `Variant.options`

## 3. listing

- [x] 3.1 Red tests: name from the options, refusals, scope first
- [x] 3.2 Red tests with Postgres: options are stored, replaced and in the stock event; every category of the list exists
- [x] 3.3 Rules, migration 0003, store, wire and events

## 4. search

- [ ] 4.1 Red tests: colour and size from the options, classifier outage, unknown filter value, every value of a closed group
- [ ] 4.2 Projection, write script and filter check

## 5. ai

- [ ] 5.1 Red tests: no colour or size from words, and no promotion into these groups
- [ ] 5.2 Seed tags and both facet groups removed; recorded answers updated

## 6. Web

- [ ] 6.1 `@fe-platform/contract/variant-options` and the options in the listing view
- [ ] 6.2 Seller form: selects, "Khác", change of category
- [ ] 6.3 Buyer: options on the product page, labels and URL check on the search page

## 7. Seed and docs

- [ ] 7.1 Seed catalogue with options, checked against the list
- [ ] 7.2 READMEs, architecture page, `FEATURES.yaml` entries, `openspec validate --strict`, `spec_sync.py --strict`

## 1. Match without accents

- [x] 1.1 Red tests: search and suggestions without accents, exact match first, an index without the folded fields
- [x] 1.2 Folding analyzer and folded multi-fields in `mapping.go`; `Search` and `Suggest` read them
- [x] 1.3 README: recreate the index and keep the projected fields

## 2. One engine for saved searches

- [x] 2.1 Red tests: the reported mode and the listings of a saved search
- [x] 2.2 One helper behind `SearchListings` and `RunSavedSearch`

## 3. Product structured data

- [x] 3.1 Red tests: in stock, out of stock, reviews, sale price, `</script>` in the title
- [x] 3.2 One `Product` block on the product page

## 4. Verification

- [x] 4.1 FEATURES.yaml entries, README, `openspec validate --strict`, tests of the touched packages
- [ ] 4.2 The e2e scenarios pass on a feature env (common run of wave 5)
- [ ] 4.3 The index reset of the README, done once on a feature env: document count, stock, sold_count and rating are the same as before (common run of wave 5)

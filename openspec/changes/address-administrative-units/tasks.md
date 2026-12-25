## 1. Data and shared packages

- [x] 1.1 `contracts/admin-units`: units of today, old units, build script and data tests
- [x] 1.2 Red test and enum `Province`, equal to the data
- [x] 1.3 Red test and Go package `contracts/admin-units`
- [x] 1.4 Red test and `@fe-platform/contract/admin-units`; images get the folder

## 2. Address form

- [x] 2.1 Red component tests: one successor, several, changed province, keyboard, failed load, axe
- [x] 2.2 `UnitCombobox` and `AddressUnitFields`

## 3. Contract

- [x] 3.1 End-to-end steps and API helpers send codes; the scenarios still collect
- [x] 3.2 Red contract tests and the address and fee messages, `buf.yaml` exception

## 4. identity

- [x] 4.1 Red tests: unknown province, foreign ward, property over all wards, names, Postgres
- [x] 4.2 Migration, store, handlers and data export

## 5. order

- [x] 5.1 Red tests: fee table over 34 provinces, address without a province, comparison by codes, erasure
- [x] 5.2 Fee, checkout, preview, stored address and erasure

## 6. Web and seeds

- [x] 6.1 Address book, checkout and product page of the buyer app
- [x] 6.2 Order views and packing slip; platform template
- [x] 6.3 Seeds send codes of the data

## 7. Docs

- [x] 7.1 READMEs, `FEATURES.yaml` entries, `openspec validate --strict`, `spec_sync.py --strict`

## 8. Common run

- [ ] 8.1 e2e: `test_addresses.py`, `test_order_user_erasure.py`, `test_advertised_price_ui.py`, `test_checkout_coherence_ui.py`, `test_order_multishop_checkout.py`, `test_d2_orders_detail.py`

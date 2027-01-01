Needs `return-lines-contract`. One lane, L. Files: `contexts/catalog/listing/**`, `contexts/catalog/migrations/listing/0006_*`.

## 1. Units come back once

- [ ] 1.1 Red: `return_stock_pg_test.go` with `TestUnitsComeBackOnce_Postgres`: the same call twice and eight times at once, and two keys for the last unit at once (Postgres)
- [ ] 1.2 Migration `0006_reservation_returns`, up and down, in `migrations_pg_test.go`
- [ ] 1.3 `ReturnStock` in the store, the service and the handler; the errors; `storetest/listing.go` with the same contract test on both stores
- [ ] 1.4 Red then green: a property test over random reserves, commits, returns, releases and sweeps in `reservation_property_pg_test.go`: stock + units held by live reservations never changes, apart from edits (Postgres)

## 2. What depends on it

- [ ] 2.1 Red then green: the release after a part came back, also one that waited for the return; the room for reserved units; `returned_quantity`
- [ ] 2.2 Red then green: the events of a return over two lines of one listing and over two listings; none for a repeat, a refusal and a deleted listing
- [ ] 2.3 Red then green: every refusal, and who may call (`return_stock_test.go` in `rpc`)

## 3. Proof and docs

- [ ] 3.1 One entry per scenario in `contexts/catalog/listing/FEATURES.yaml`; README
- [ ] 3.2 `make check UNIT=listing` with real stores; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

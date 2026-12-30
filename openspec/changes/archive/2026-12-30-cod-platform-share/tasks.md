## 1. e2e track

- [x] 1.1 `payment/cod_platform_share.feature`; steps; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries

## 2. Contract

- [x] 2.1 Red contract tests; `order.proto`, `payment.proto`, `xu.proto`; `buf lint`, `buf breaking`

## 3. payment (integration)

- [x] 3.1 Red tests: one credit, both orders of the events, hold, table of endings
- [x] 3.2 Migration `0009`, store, handler, service

## 4. promotion (integration)

- [x] 4.1 Red test and `ReturnXu`

## 5. order (integration)

- [x] 5.1 Red tests: split, three ways, races, sweep with promotion down, event fields
- [x] 5.2 Migration `0009`, store, service, dispute handler, events, RPC

## 6. Readers

- [x] 6.1 notification text; buyer and seller screens (vitest)

## 7. Docs

- [x] 7.1 READMEs, CONTEXT_MAP

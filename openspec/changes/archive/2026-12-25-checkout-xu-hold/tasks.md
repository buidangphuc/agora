## 1. e2e track

- [x] 1.1 `order/checkout_xu.feature`: three shops share 10001 xu; steps; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries of `promotion` and `order`

## 2. Contract

- [x] 2.1 Red contract test; `xu.proto`, `order.proto`, `refusal-reasons.json`; `buf lint`, `buf breaking`

## 3. promotion (unit, integration)

- [x] 3.1 Red tests: hold, bind, release, sweep, return rule, erasure, scopes
- [x] 3.2 Migration, store, handler, sweep

## 4. order (unit, integration, property)

- [x] 4.1 Red tests: split, saga faults, refusals, cancels, preview
- [x] 4.2 Migration, quote, saga steps, cancel, sweep, client

## 5. Docs

- [x] 5.1 READMEs

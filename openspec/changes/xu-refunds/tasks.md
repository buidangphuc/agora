## 1. e2e track

- [x] 1.1 `payment/xu_refunds.feature`: two returns, a cancel, a direct refund; steps; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries

## 2. Contract and split

- [x] 2.1 Red contract tests; `payment.proto`, `order.proto`; `buf lint`, `buf breaking`
- [x] 2.2 Red property test; `packages/go/pkg/refundsplit`

## 3. payment (unit, integration)

- [x] 3.1 Red tests: split, parallel refunds, entries in both orders, held funds, view, event, provider
- [x] 3.2 Migration `0008`, store, event, RPC

## 4. promotion (unit, integration)

- [x] 4.1 Red tests: return once, race with a release, erased buyer, unknown hold, consumer
- [x] 4.2 Migration `0011`, store, consumer, topic, wiring

## 5. order (unit, integration)

- [x] 5.1 Red tests: cap in value, goods amount, direct refund with xu
- [x] 5.2 Service, store, events

## 6. Readers

- [x] 6.1 notification texts
- [x] 6.2 Web views, buyer and seller refunds (vitest)

## 7. Docs

- [x] 7.1 READMEs, CONTEXT_MAP, DATA_ARCHITECTURE

## 1. e2e track

- [x] 1.1 `payment/xu_settlement.feature`: orders paid with xu only, mixed and plain credit the same; steps; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries of `order` and `payment`

## 2. Contract

- [x] 2.1 Red contract tests; `payment.proto`, `order.proto`; `buf lint`, `buf breaking`

## 3. payment (unit, integration)

- [x] 3.1 Red tests: settle by event, credit, cancel of 0, refusals, settlement view
- [x] 3.2 Migration `0006`, store, settlement handler, service, RPC

## 4. order (unit, integration)

- [x] 4.1 Red tests: method per order, refusal, reminder, breakdown
- [x] 4.2 Placement, reminder query, event

## 5. Readers

- [x] 5.1 notification: order value; analytics and referral tests
- [x] 5.2 Web views, seller and buyer screens (vitest)

## 6. Docs

- [x] 6.1 READMEs

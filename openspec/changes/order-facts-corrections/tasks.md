## 1. e2e

- [x] 1.1 [e2e] capability: order-facts scenario: "Net order facts: A cancelled order leaves the seller's revenue"
- [x] 1.2 [e2e] capability: order-facts scenario: "Net order facts: A partial return lowers the revenue and keeps the units"
- [x] 1.3 [e2e] capability: demand-forecast-job scenario: "FNJ-21 The forecast counts net units"

## 2. Contract and order

- [x] 2.1 Red descriptor tests, then the new fields of `OrderCancelled` and `ReturnRefunded`
- [x] 2.2 `OrderCancelled` with the lines and the paid time of the claimed order
- [x] 2.3 `ReturnRefunded` with the lines, the paid time, the goods value and the running refund, also under concurrent refunds
- [x] 2.4 README and FEATURES.yaml of `order` and `contracts`

## 3. Analytics

- [x] 3.1 `line_amount` and `recorded_at` in the `order_facts` schema
- [x] 3.2 Compensating rows for both events, with the property test over splits and orders of refunds
- [x] 3.3 View `order_facts_net`
- [x] 3.4 Every report query reads the view, the memory repository included
- [x] 3.5 README and FEATURES.yaml of `analytics`

## 4. Consumers of the export

- [x] 4.1 `forecast` sums sales and corrections per sale day
- [x] 4.2 `featurestore` reads PAID rows only; `features.lock` does not change
- [x] 4.3 README and FEATURES.yaml of both units

## 5. Docs

- [x] 5.1 ADR-0013: horizon, finished stages, the open question in Consequences
- [x] 5.2 BACKLOG: revenue days are cut at UTC midnight and not at midnight in Vietnam

## 6. Verification

- [x] 6.1 Suites of `contracts`, `order`, `analytics`, `forecast` and `featurestore`
- [x] 6.2 `openspec validate order-facts-corrections --strict` and `spec_sync.py order-facts-corrections --strict`
- [ ] 6.3 e2e green for `analytics/net_order_facts.feature`, the order, return and cockpit features, after a reset of the warehouse volume

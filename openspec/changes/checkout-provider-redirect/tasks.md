## 1. e2e track

- [x] 1.1 One helper for the pay page and the page of the mock provider; the pay, checkout and retry scenarios use it; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries of `apps/buyer`

## 2. apps/buyer (unit, component)

- [x] 2.1 Red tests: actions, button, simulator, outcome, pay page, provider and return pages
- [x] 2.2 `startPayment`, `getPaymentAttempt`, `completeMockPayment` in the gateway module; the actions of `features/payment`
- [x] 2.3 Pay page with one button, page of the mock provider, return page
- [x] 2.4 Remove the next-order step, `processMockPaymentAction` and the unused gateway calls

## 3. Verification

- [x] 3.1 README of `apps/buyer`; `openspec validate --strict`; lint, types and the touched tests
- [ ] 3.2 e2e run of the pay, checkout and retry scenarios, once with the other lanes

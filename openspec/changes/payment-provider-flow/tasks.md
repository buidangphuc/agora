## 1. e2e track

- [x] 1.1 `payment/provider_payment.feature` with its steps: two shops, one cancelled order; `pytest --collect-only`. The repeated, changed and lost callbacks are proven by the tests of `payment`
- [x] 1.2 FEATURES.yaml entries of `payment` and `gateway` for every scenario

## 2. Contract

- [x] 2.1 `StartPayment`, `GetPaymentAttempt`, `HandleProviderCallback`, `CompleteMockPayment` in `payment.proto`; `buf lint`, `buf breaking`

## 3. payment (unit, integration)

- [x] 3.1 Red tests: attempts, callbacks, races, the port contract, access
- [x] 3.2 Migration `0004_payment_attempts`, stores and fakes
- [x] 3.3 Provider port, mock adapter, callback core, sweep, settings
- [x] 3.4 RPCs; `ProcessMockPayment` through one attempt and one signed callback

## 4. gateway (unit)

- [x] 4.1 Red tests: raw request, failures, limit, log line, the internal call is not routed
- [x] 4.2 Callback route, limiter, forwards

## 5. Verification

- [x] 5.1 ADR-0025, READMEs of `payment` and `gateway`, compose and the e2e overlay
- [x] 5.2 `openspec validate --strict`; gate jobs `specs features repo proto tdd`
- [ ] 5.3 e2e run of `payment/provider_payment.feature` and the payment features, once with the other lanes

## 1. e2e track

- [x] 1.1 Helpers that place an order which is then paid online use an online method (`checkout`, `place_order`, `place_and_pay`, `given_order`, cockpit, ga4, ofb, rah, analytics erasure); `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries of `payment`, `gateway` and `apps/buyer` for every scenario

## 2. Contract

- [x] 2.1 Red contract test: `ListPaymentMethods` and the rules in the comments
- [x] 2.2 `ListPaymentMethods` in `payment.proto`, `PAYMENT_METHOD_DISABLED` in `refusal-reasons.json`; `buf lint`, `buf breaking`

## 3. payment (unit, integration)

- [x] 3.1 Red tests: the list per adapter, the method from the order, the refusals, the existing transaction
- [x] 3.2 `Provider.Methods`, `Service.PaymentMethods`, `CreatePayment` without a method argument, the reason

## 4. gateway (unit)

- [x] 4.1 Red tests: open to visitors, forwarded as a read
- [x] 4.2 Forward `ListPaymentMethods`

## 5. Web (unit, component)

- [x] 5.1 Red tests: buyer checkout, pay page, gateway module, refusal table; template options and action; gap G6
- [x] 5.2 Buyer checkout and pay page
- [x] 5.3 Template checkout; remove row G6

## 6. Verification

- [x] 6.1 READMEs of `payment` and `gateway`; `openspec validate --strict`; gate jobs `specs features repo proto tdd`

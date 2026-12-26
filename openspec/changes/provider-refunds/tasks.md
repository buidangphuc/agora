## 1. e2e track

- [x] 1.1 `payment/provider_refund.feature` with its steps: cancel; `pytest --collect-only`. The second payment and the failed refund with a retry are proven by the tests of `payment`
- [x] 1.2 FEATURES.yaml entries of `payment`, `gateway`, `contracts`, `apps/admin` and `apps/buyer`

## 2. Contract

- [x] 2.1 `ListProviderRefunds`, `ResolveProviderRefund`, `PaymentRefund.provider_status`, the audit action, the refusal reasons; `buf lint`, `buf breaking`

## 3. payment (unit, integration)

- [x] 3.1 Red tests: one refund per key, the sum of a receipt, timeout, replicas, failure, by hand, access, audit
- [x] 3.2 Migration `0005_provider_refunds`, stores and fakes
- [x] 3.3 Port, mock adapter, sweep, RPCs, setting

## 4. gateway (unit)

- [x] 4.1 Admin procedures and forwards

## 5. Web (unit, component)

- [x] 5.1 Admin tab "Hoàn tiền"
- [x] 5.2 Refunds on the buyer's order detail

## 6. Verification

- [x] 6.1 READMEs, ADR-0025; `openspec validate --strict`; gate jobs `specs features repo proto tdd`
- [ ] 6.2 e2e run of `payment/provider_refund.feature`, once with the other lanes

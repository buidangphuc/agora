## 1. e2e track

- [x] 1.1 `promotion/xu_account.feature`: check-in and reward are one balance; steps and support; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries of `promotion`, `engagement`, `gateway`, `apps/buyer` and `apps/admin`

## 2. Contract

- [x] 2.1 Red contract test: `XuService` and the removal from `engagement`
- [x] 2.2 `xu.proto`, `engagement.proto`, `buf.yaml` entry; `buf lint`, `buf breaking`

## 3. promotion (unit, integration)

- [x] 3.1 Red tests: expiry dates, parallel bookings, check-in, reward, sweep, erasure, paging, report, scopes, setting
- [x] 3.2 Migration `0004`, store, handler, consumer, sweep, setting

## 4. engagement (unit, integration)

- [x] 4.1 Tests without check-in and loyalty
- [x] 4.2 Remove RPCs, store, erasure steps; migration `0003`

## 5. gateway (unit)

- [x] 5.1 Red tests: visitor refused, reads retried, report gated
- [x] 5.2 `XuForwarder`; the engagement forwarders go

## 6. Web (unit, component)

- [x] 6.1 Red tests: gateway module, widget, `/account/xu`, referral link, deletion screen, admin card
- [x] 6.2 Buyer and admin code

## 7. Docs

- [x] 7.1 ADR-0024, CONTEXT_MAP, READMEs

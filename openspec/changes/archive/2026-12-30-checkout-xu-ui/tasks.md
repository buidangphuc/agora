## 1. e2e track

- [x] 1.1 `frontend/checkout_xu_ui.feature`; page object; a first purchase in the xu steps; `pytest --collect-only`
- [x] 1.2 FEATURES.yaml entries

## 2. Contract

- [x] 2.1 Red contract tests; `order.proto`, `payment.proto`, `xu.proto`, refusal reason; `buf lint`, `buf breaking`

## 3. Services

- [x] 3.1 Red tests and code of `order`: first purchase, preview, owed xu gauge
- [x] 3.2 Red tests and code of `payment`: xu income, limits, settings
- [x] 3.3 Red tests and code of `promotion`: report, order of an entry, counters

## 4. Buyer app (vitest)

- [x] 4.1 Red tests: switch, sums, 0 dong, placement, refusals
- [x] 4.2 Red tests: order list and page, cancel, return, xu page
- [x] 4.3 Screens

## 5. Admin app (vitest)

- [x] 5.1 Red tests and screens: payout mark, xu card

## 6. Alert and docs

- [x] 6.1 Alert with its test, runbook, READMEs

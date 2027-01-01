Needs nothing of the step. Can be built and merged before logistics step L3.

## 1. Contract

- [x] 1.1 Red: `contracts/platform/payment/v1/plain_answers_contract_test.go`; `payment.proto` as in the design; the entry `payment.v1.PaymentRefund.reason` leaves the allow list of `contracts/fixed_sets_contract_test.go`, because the field is deprecated; `make proto`; `buf breaking` (contract)

## 2. `payment`

- [x] 2.1 Red: `rpc/refusal_reasons_test.go` over all rules and the cases of the table; the rows of `refusal-reasons.json` (unit, contract)
- [x] 2.2 Sentinel errors for the bare status errors; one table in `NewHandler`
- [x] 2.3 Red then green: `payment/provider_refund_error_test.go`, `rpc/provider_refund_test.go` with the filter by order and its plan (unit, integration)
- [x] 2.4 Red then green: `ProcessMockPayment` without a sentence

## 3. Apps

- [x] 3.1 Red then green: `views/payment.test.ts`, `views/labels.test.ts`, `views/enum-coverage.test.ts` (unit, vitest)
- [x] 3.2 Red then green: `refusals.contract.test.ts` of buyer and admin, `actions.test.ts` of the seller for the payout, each with every new reason
- [x] 3.3 Red then green: `RefundsView.test.tsx`, `PaymentView.test.tsx`, `app/admin/payouts/refunds/page.test.tsx` (component, axe)

## 4. Docs and proof

- [x] 4.1 README of `payment`; one `FEATURES.yaml` entry per scenario in `payment`, `admin`, `buyer`, `seller`
- [x] 4.2 `make check UNIT=contexts/payment/payment`; `go test ./contracts/...`; `npm run check` of `packages/web` and the three apps; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

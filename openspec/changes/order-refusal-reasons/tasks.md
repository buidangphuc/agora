## 1. team-order

- [x] 1.1 Red tests: `internal/rpc/reasons_test.go`
- [x] 1.2 go-sdk v1.2.0, error rules with reasons, no title or voucher code in logged errors

## 2. Apps

- [x] 2.1 Red tests: buyer and seller action tests by reason, generic message, old service without reasons
- [x] 2.2 Buyer: `lib/action-error.ts`, `features/order/refusals.ts`, every action fallback
- [x] 2.3 Seller: the same, and one `ErrorInfo` definition

## 3. Docs

- [x] 3.1 READMEs of team-order, team-frontend and team-frontend-seller
- [x] 3.2 FEATURES.yaml entries of the three units

## 4. Verification

- [x] 4.1 `openspec validate order-refusal-reasons --strict`, `spec_sync.py order-refusal-reasons --strict`
- [x] 4.2 Full suites of team-order, team-frontend and team-frontend-seller
- [x] 4.3 `ci_local.sh specs features repo`

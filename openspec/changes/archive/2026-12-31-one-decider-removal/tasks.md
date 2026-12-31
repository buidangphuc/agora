## 1. Search

- [x] 1.1 Red: `contracts/platform/order/v1/one_decider_contract_test.go`: the removed names are not in the descriptors, the two field numbers and names of `OrderCancelled` are reserved, `DisputeResolved` is still there (contract)
- [x] 1.2 Search `RefundPayment`, `PaymentRefunded`, `ReturnRefunded`, `ReturnRequested`, `ReturnSettledOutside`, `CodPlatformShareReversed`, `OrderRefundRecorded` in `apps`, `edge`, `contexts`, `packages`, `e2e`, `infra`: list the hits in the report

## 2. Services

- [x] 2.1 `order`: the writers of the table and the golden file `return_refunded` go; `units.yaml` (unit, integration)
- [x] 2.2 `payment`: the helper `undoOf`, the tests on the new event and on the golden files of `UndoDecided`, green beside the old handlers; then the handlers, the RPC, the outbox of refunds and rule 2 go (unit, integration, property)
- [x] 2.3 `promotion`: the consumer with its settings and tests (unit)
- [x] 2.4 The gateway forwarder and its line (contract)

## 3. Contract

- [x] 3.1 The deletions as in the design; `make proto`; `buf breaking` with `payment.proto` in two lists (contract)
- [x] 3.2 The descriptor tests that pin removed names: `net_facts_compat`, `discovery_compat`, `xu_refund_contract` (order and payment), `cod_share_contract`, `lifecycle_compat`, `monetization_compat`, `identity/v1/trust_legal_compat`, `fixed_sets_contract_test.go`, `gen_lifecycle_contract_test.sh`; `event_types_contract_test.go` as in the design
- [x] 3.3 `payment.admin_refund` leaves the four places of the audit catalogue

## 4. Infra, docs, manifests

- [x] 4.1 Topic lists and their tests (`contexts/growth/promotion/internal/config/deliverables_test.go:107`)
- [x] 4.2 The docs of the design; `docs/runbooks/reconciliation.md`
- [x] 4.3 `FEATURES.yaml`: about 80 entries of `payment` name the RPC in their contract field; entries of deleted tests go with the commit trailer `Counts-Fall`; `apps/seller/FEATURES.yaml:2085,2114`

## 5. Proof

- [x] 5.1 `make check` for `order`, `payment`, `promotion`, `gateway`, `analytics`, `notification`, `referral` with no skipped test; `go test ./contracts/...`; `npm run check` in the apps
- [x] 5.2 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 5.3 After the merge, on `dev`, with the data reset: `order/{goodwill_refund,direct_refund,cash_refund,cod_refund_claims,return_refund_settlement,dispute_refund,banned_seller_orders,multishop_checkout,checkout_xu}`, `payment/{admin_refund_audit,cumulative_refunds,psc_commission,xu_refunds,xu_settlement,cod_platform_share,plp_refund_deduction,provider_refund,unpaid_cancel}`, `admin/{finance_team,order_team}`, `referral/referral_reward`, `analytics/net_order_facts`, `notification/order_work`, `seller/return_refund_ui`, `frontend/dispute_cases_ui`

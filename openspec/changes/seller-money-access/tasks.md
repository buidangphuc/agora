Needs `seller-money-contract`. Runs beside the other lanes and is merged at any time after it; archived after `payout-states`, `wallet-corrections` and `order-statement-and-loose-money`, which hold the tests of `finance-staff-access`. Files: `edge/gateway/**` and `contexts/identity/identity/README.md`.

## 1. Edge

- [ ] 1.1 `make proto`; compare the blocks of the two deltas and the shared tests with `origin/main`, because M6 and M7 change `rpc_classification_test.go`, `write_once_test.go` and `policy_test.go` too
- [ ] 1.2 Red: the four staff calls in `finance_policy_test.go` (`TestFinanceCallsNeedTheirPermission`) and `policy_test.go` (`TestAdminProceduresPinnedSet`, `TestPromotionAndStaffPolicyEntries`); a service with `wallet.view` or `wallet.adjust` in `old_scopes_test.go` (`TestAServiceWithAStaffNameIsRefused`); the five calls out of `internalRPCs`; the reads and writes in `write_once_test.go`; `wallet.view` and `wallet.adjust` in the tokens of the four files that carry every permission (unit)
- [ ] 1.3 Red: `seller_money_test.go` with `TestACorrectionReachesPaymentUnchangedAndOnce`, `TestTheStatementReachesPaymentWithTheCaller` and `TestACorrectionLeavesNoValueInTheLog`; the correction with `also_settles`, the statement with `other_seller_ids` (unit)
- [ ] 1.4 Green: four entries in `policy.go`, five forwarders in `payment.go`
- [ ] 1.5 `payout_queue_test.go`: a decision with a `failure` in the place of the typed reason (unit)

## 2. Docs

- [ ] 2.1 README of `gateway`: the paragraph of the payouts, the sentence about the statement, `ResolvePayout` out of the list of 501, the number of gated calls counted from the map
- [ ] 2.2 README of `identity`: the three places of the design
- [ ] 2.3 One entry for each new scenario in `edge/gateway/FEATURES.yaml`, and the changed texts of `gateway.finance-rights-pinned-set` and the four of `payout-queue-edge`

## 3. Proof

- [ ] 3.1 `make check UNIT=gateway`; `go test ./contexts/identity/identity/internal/app/...` for the test that reads the README
- [ ] 3.2 Before the archive: each test that `finance-staff-access` names exists in `payment` and is green, `TestNobodyDecidesTheOwnPayout` and `TestNoServiceResolvesAPayout` among them
- [ ] 3.3 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

No e2e scenario of its own: `seller-money-e2e-and-removals` goes through the edge with `CreateAdjustment`, `ListSellerDebts` and `GetOrderStatement` (a correction that opens a debt, the write-off that closes it, the statement of a cash order) and keeps `Finance team: Rejects a payout`.

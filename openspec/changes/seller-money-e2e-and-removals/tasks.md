Needs all other changes of the step in the branch. Sections 1, 2, 4 and 5.1 to 5.3 go into the one PR of changes 1 to 8. Section 3 with 5.4 and 5.5 is the last PR, opened when 5.3 is green.

## 1. Before the work

- [x] 1.1 Compare the texts of the pages in `design.md` with the merged apps, and the blocks of the deltas with `openspec/specs` as it is then
- [x] 1.2 Search again for what goes, by the list in `design.md`; a caller that another part left is reported to that part
- [x] 1.3 Read the changes of M6 and M7 in `plan.md` and in the shared e2e files, and keep both sides

## 2. e2e, in the PR of changes 1 to 8

- [x] 2.1 Page objects: states, buttons and dialogs of `admin_payouts_page.py`; new `admin_debts_page.py` and `admin_wallets_page.py`; the statement in `admin_payments_page.py` and `seller_order_detail_page.py`
- [x] 2.2 `admin/payout_queue.feature`: the two present scenarios in two steps, at the end of the first a transfer for a payout that was recorded as not sent, which keeps the dialog open with the transfer code, `canApprove` in place of `canComplete` in `payout_queue_steps.py`, and `Payout queue: The bank returns a payout that was paid` (e2e)
- [x] 2.3 `admin/finance_team.feature` and `admin/staff_groups.feature`: the reason as a choice, the outcome APPROVED (e2e)
- [x] 2.4 `admin/wallet_corrections.feature` `Wallet corrections: A correction opens a debt and a write-off closes it` (e2e)
- [x] 2.5 `seller/order_statement.feature` `Order statement: A cash order says what the seller has in hand` (e2e)
- [x] 2.6 `payment/psc_commission.feature` reads the statement (e2e)
- [x] 2.7 `pytest --collect-only`; an `automated` entry with `covered_by` for each scenario in `FEATURES.yaml` of `payment`, with the services that the scenario checks. No file of `e2e` names what section 3 removes

## 3. Removals, the last PR

- [ ] 3.1 Red: `contracts/platform/payment/v1/older_seller_money_contract_test.go` `TestTheOlderWaysOfTheSellersMoneyAreGone` (contract)
- [ ] 3.2 Red: the two entries leave `contracts/fixed_sets_contract_test.go`; `TestAFixedSetDoesNotTravelAsText` names both fields (contract)
- [ ] 3.3 Before the older call goes: `order_statement_figures_test.go` with the figures of `get_order_settlement_test.go`, and `TestReadingAStatementWritesNothing`, green against `GetOrderStatement`, red once with a commission of the wrong sign (integration)
- [ ] 3.4 `payment.proto` without the call, the messages and the fields; `make proto`; `buf lint`; `buf breaking`; the contract tests of the list in `design.md`
- [ ] 3.5 `payment`, `gateway` and `apps/admin` without the older code, the line that fills `CanComplete` in `rpc/payout_queue.go` and the tests that read the field included; 3.1 and 3.2 are green
- [ ] 3.6 README and `FEATURES.yaml` of `payment`, `gateway`, `contracts` and `admin`; a commit with `Counts-Fall: the scenarios of the older settlement call go with it`

## 4. Docs, in the PR of changes 1 to 8

- [ ] 4.1 `plans/money-flows/plan.md` and `plans/money-flows/run/wave-8.md`; the last PR adds the run on `dev` and the removals
- [x] 4.2 `docs/adr/0029`
- [x] 4.3 `docs/legal/cau-hoi-dpo-phap-che.md` and its check table

## 5. Proof

- [x] 5.1 First PR: `make check UNIT=payment` and `npm run check` of `apps/admin`, whose `FEATURES.yaml` entries name the scenarios; `pytest --collect-only` in `e2e`
- [ ] 5.2 Each PR: `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 5.3 After the first PR is on `dev`: `admin/{payout_queue,finance_team,staff_groups,wallet_corrections}`, `seller/{order_statement,payout_hold}`, `payment/{psc_commission,cod_platform_share,xu_settlement,xu_refunds}` (e2e)
- [ ] 5.4 Last PR: `make check UNIT=payment`, `make check UNIT=gateway`, `go test ./contracts/...`, `npm run check` of `packages/web`, `apps/seller` and `apps/admin`
- [ ] 5.5 After the last PR is on `dev`: `admin/payout_queue`, `seller/order_statement`, `payment/{psc_commission,xu_settlement,xu_refunds}` (e2e)

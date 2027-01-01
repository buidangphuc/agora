Needs `seller-money-contract`. Runs beside the other lanes of M8 in its own worktree and is merged at any time after `seller-money-contract`. `payment` produces the events only after its lanes are merged; the tests here use the ten golden files of the contract change.

Owns `contexts/messaging/**`, `contracts/event_types_contract_test.go`, `infra/compose/topics.txt`, `infra/gitops/platform/infra/redpanda.yaml`, `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py`, one entry of `infra/gitops/FEATURES.yaml`, `tools/asdlc/tests/test_compose_go_services.py`, `docs/architecture/**` and `docs/adr/0009*`.

## 1. Before the code

- [x] 1.1 Compare the three MODIFIED blocks and the lines of the design with `main`; copy a block again when M6 or M7 changed it

## 2. Notices

- [x] 2.1 Red: `events/payment_notices_test.go` (new): `TestEveryPaymentEventGivesTheNoticeOfTheTable` over every value of `PayoutStatus`, `SellerBalanceChange` and `UndoTransferState`, the versions 1 to 5, with and without an order, and every reason; `TestARetryOfATransferIsToldOnce`; `TestAPaymentEventWithoutAReaderIsAcknowledged`; `TestABrokenPaymentEventIsPermanent` (unit)
- [x] 2.2 Red: `events/payment_golden_test.go` (new): `TestTheGoldenEventsOfPaymentReachTheirReaders` (contract)
- [x] 2.3 Red: `events/payment_notices_pg_test.go` (new): `TestAPaymentEventIsToldOnce`, `TestAFailedNoticeOfAPayoutIsRetried`, `TestAnErasedReaderOfPaymentGetsNoNotice` (integration)
- [x] 2.4 `events/payment_notices.go`, then `events/payment.go` with the consumer name in `events.go`
- [x] 2.5 Red then green: a payout in `TestAStoredSwitchDoesNotStopMoney` (`events/prefs_gate_test.go`); one event of each type in `TestEveryNoticeHasAnAudience`; delete `codesWithoutAWriter` (`events/audience_test.go`) (integration, unit)
- [ ] 2.6 Red then green: the three types at `notification` in `consumedOverKafka` of `contracts/event_types_contract_test.go` (contract)

## 3. Consumer and topic

- [x] 3.1 Red: `TestConsumerSettingsDefaults` (`config/config_test.go`), `TestAPayoutReachesTheInbox` (`app/broker_test.go`, with `app/helpers_test.go`) (unit, integration)
- [x] 3.2 Settings in `config/config.go` and `.env.example`; the row in `app/app.go`
- [x] 3.3 Red: the topic in `test_compose_go_services.py` and `test_deploy_go_sdk_v1_manifests.py`; then `topics.txt` and `redpanda.yaml` with loop, access list and overview (unit)

## 4. Docs and proof

- [x] 4.1 The documents of the design
- [x] 4.2 `FEATURES.yaml` of `notification`: one entry per new scenario in one block at the end; the changed texts of older entries, also in `infra/gitops/FEATURES.yaml`
- [ ] 4.3 `make check UNIT=contexts/messaging/notification`; `go test ./contracts/...`; `python -m pytest tools/asdlc/tests/test_compose_go_services.py tools/asdlc/tests/test_compose_lint.py infra/gitops/tests`
- [x] 4.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

E2e belongs to section 2 of `seller-money-e2e-and-removals`, in the same PR as this change: the payout that is approved, paid and returned by the bank is read by its seller as 150, 151 and 152, and the correction that opens a debt and the write-off that closes it as 155 and 156. 153, 154, 157, 158 and 160 to 163 are proven by 2.1 to 2.3.

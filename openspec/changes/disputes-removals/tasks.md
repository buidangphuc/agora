Last of the step, one lane. Needs all other changes of the step on one branch, and M6 when it is merged. It is archived last.

- [ ] 1.1 Search `openspec/specs`, `openspec/changes`, `docs` and the READMEs for `DisputeResolved`, `can_escalate`, `canEscalate`, `defendant_id` and `GetReturnRequest`; copy every block of the deltas again from the then present text. Read each use of `defendantId` and `defendant_id` in `e2e` and `tools/seed`. Compare the files that name `DisputeResolved` with the table "What only names it"
- [ ] 1.2 Red: `contracts/platform/order/v1/dispute_removal_contract_test.go` `TestTheOlderDisputeIsGone` with the reserved numbers and the search (contract)
- [ ] 1.3 Red: `O/rpc/order_return_read_test.go` `TestGetReturnRequestServicePrincipalDenied` (unit). `views/no-own-rules.test.ts` with the rule about a dispute: green at once, so plant `d.status === "OPEN"` in the buyer app and see it red (source)
- [ ] 1.4 The three proto files and both exceptions in `contracts/buf.yaml`; `make proto`; `buf lint`; `buf breaking`; the contract tests of the table "What only names it"
- [ ] 1.5 `order`: `GetReturnRequest` without the service, `toWireOrderReturn` alone, `CanEscalate` only in the store; the tests read DISPUTE from `ListOrderUndos` (unit, integration)
- [ ] 1.6 Tests of `engagement`, `analytics` and `edge/gateway`; `packages/web/contract` and the fixture of the seller app; the description of `e2e/tests/e2e/features/order/dispute_refund.feature`. Then `TestTheOlderDisputeIsGone` is green
- [ ] 1.7 `FEATURES.yaml` of `contracts`, `order`, `engagement` and `analytics`: scenarios that changed their title or went, with `Counts-Fall:` where a count falls; the READMEs
- [ ] 1.8 The docs of the design: `CONTEXT_MAP.md`, ADR-0029, the plan, the record of the wave
- [ ] 1.9 `make check` of `order`, `engagement`, `analytics` and `gateway`, `go test ./contracts/...`, `npm run check` of `packages/web` and the three apps, `pytest --collect-only`, `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 1.10 After the deploy to `dev`: the features that `disputes-in-apps` lists, because the whole step is released at once (e2e)

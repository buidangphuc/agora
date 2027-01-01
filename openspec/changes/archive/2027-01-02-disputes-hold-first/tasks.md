One lane, in its own worktree from the commit of `dispute-contract`. Runs beside `dispute-holds-in-order`, `cash-debts`, `notices-of-disputes` and the app lanes. It owns `contexts/community/**` and three rows of `contracts/testdata/refusal-reasons.json`; M6 and M8 change neither.
The e2e scenarios of the step belong to the e2e lane of `disputes-in-apps`. It also changes the steps that exist: every dispute names a return (`security/dispute_access.feature` names none today), and every ruling for the buyer sends an award.

## 1. Table

- [x] 1.1 Compare every MODIFIED block of the deltas, and every ADDED block that replaces a removed one, with `main`; copy a changed one again. Take the next free number of the migration
- [x] 1.2 Red: `store/dispute_award_pg_test.go` with the CHECKs, a row without a limit and the migration up and down over old rows (integration)
- [x] 1.3 `0002_dispute_awards`, the file list in `migrations_pg_test.go`; the seeds of `erase_pg_test.go` and `pgtest_dispute_user_test.go` get a return and a limit

## 2. Input

- [x] 2.1 Red: `engagement/dispute_input_test.go`, every limit on both sides (unit)
- [x] 2.2 `engagement/dispute_input.go`; then the property test that Postgres takes every text that passes (integration)

## 3. Store

- [x] 3.1 Red: `store/facts_pg_test.go` `TestARulingEnqueuesOneDisputeChanged`, the event of a new dispute without a trace of its buyer (`TestAnOpenedDisputeIsAnnouncedWithoutItsBuyer`), `whole_award` for a part and for the whole, the version in `pgtest_dispute_test.go`, a failed event that rolls the dispute back (integration)
- [x] 3.2 Insert with its event, one `UpdateDispute`, `HasOpenDispute` with its plan test; `ResolveWithEvent` goes; the fake with the same rules and its tests in `dispute_test.go`

## 4. Hold first

- [x] 4.1 Red: `upstream/dispute_hold_test.go` (each code, a hanging `order`, an answer without a seller, a limit of 0) and `upstream/principal_test.go` (the scope of each call) (unit over gRPC)
- [x] 4.2 `upstream/dispute_hold.go`; `GetReturn` with its tests goes
- [x] 4.3 Red: `rpc/dispute_hold_pg_test.go` with every row of "Where it can stop", also a caller who leaves while `order` still waits; `rpc/disputes_escalation_test.go` and `rpc/authz_test.go` with a fake that holds (integration, unit)
- [x] 4.4 `CreateDispute` in service and handler, `ReturnReader` goes, `app.go`

## 5. Award

- [x] 5.1 Red: `rpc/dispute_award_test.go`, an unknown ruling number in `disputes_escalation_test.go`, the metadata in `disputes_audit_test.go` (unit)
- [x] 5.2 The checks in `ResolveDispute`, `AwardError`, the fields 13 to 16 in `toWireDispute`
- [x] 5.3 The rows of the error table with `TestErrorTableKeepsDomainCodes`; DISPUTE_OPEN and DISPUTE_NOT_ALLOWED for `buyer` and AWARD_INVALID for `admin` in `refusal-reasons.json`
- [x] 5.4 Red: `TestTheSellerGetsNoTypedText` in `rpc/disputes_escalation_test.go` for both reads and each reader; then `withoutTypedText` in `rpc/disputes.go` (unit)

## 6. Docs and proof

- [x] 6.1 README of `engagement`: the rows of `CreateDispute`, `GetDispute`, `ListOrderDisputes` and `ResolveDispute`, what it calls in `order` and with which scope, `DisputeChanged` in "Events", the migrations, "Dispute creation fails closed"
- [x] 6.2 `FEATURES.yaml`: one entry per scenario, those of dropped scenarios go, the count in the README
- [x] 6.3 `make check UNIT=contexts/community/engagement` green with no skipped test
- [x] 6.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [x] 6.5 On the merged branch of the step: `go test ./contracts/...`, which needs the lanes of `order` and of the apps (event types, refusal reasons)

Needs the commit of `dispute-contract` and nothing else. Runs beside `disputes-hold-first`, `cash-debts`, `notices-of-disputes` and the app lanes. Stands on `main` as it is; M6 comes in with task 10.
Three lanes, each in its own worktree; the design lists the files of each ("Lanes and files"):

| Lane | Tasks | Starts from |
|---|---|---|
| base | 1 to 3, one after another | the commit of `dispute-contract` |
| rulings | 4 to 6, one after another | the last commit of base |
| queue | 7 and 8 | the last commit of base, beside rulings |
| one builder | 9 to 11 | rulings and queue merged |

Together they own `contexts/ordering/**`, `edge/gateway/**`, the line for `order` in `contracts/event_types_contract_test.go` and three rows of `contracts/testdata/refusal-reasons.json`.

## 1. Base: what compiles

- [x] 1.1 Compare every block of the deltas with `main` and copy a changed one again; the next free number of the migration
- [x] 1.2 `store/dispute_hold.go` with `DisputeHold`, `Holds`, `HoldAsk`, `Award`, `HoldAnswer`, `DisputeNews`, `Ruling`, `DisputeHoldRepository` and its four methods as the stubs of the design; the new signature of `RuleReturn` with its callers; `store/fake/dispute.go`. `go vet ./...` and every test of today green (unit, integration)
- [x] 1.3 Red: up, down and up in `store/migration_test.go`; the rows that the constraints refuse, a note beside `ruled_for_buyer` among them (integration). Then migration `0014_dispute_holds`
- [x] 1.4 Red, each on its assertion and not on a compile error: `store/dispute_hold_pg_test.go` `TestAnOpenDisputeStopsTheRelease` (the order is released) and `TestARulingAfterDaySevenStillChangesTheCash` (the sweep has ended the cash) (integration). Their first half turns green with 3, their rulings with 5

## 2. Base: the rule and the reads

- [x] 2.1 Red: `store/dispute_hold_test.go` `TestWhenAReturnCanBeDisputed` with every row of the table; the deadlines in `store/stage_test.go` `TestTheDeadlineIsTheOneThatActs`, with an unconfirmed hold before and after the end for a rejection and for a report; new rows in `order/can_escalate_test.go` (unit)
- [x] 2.2 `CanEscalate`, `AwardLimit`, `MayDispute`, `HoldClosable`; `StageDeadline` and `ShownDeadline`
- [x] 2.3 Red: one query more in `store/undo_input_pg_test.go` `TestTheListNeedsAFixedNumberOfQueries` (integration). Then `readHolds` in `readUndoInput`, `ReadUndoInputs`, `attachUndos`; `awarded_value` and `ruled_at` in `undoColumns` and `writeUndo`

## 3. Base: opening, confirming, closing

- [x] 3.1 Red: the tests of T1, T2 and T4 in `store/dispute_hold_pg_test.go`, the race of hold and release included; the limits of `TestTwoDisputesShareWhatIsLeft`, whose rulings wait for 5 (integration)
- [x] 3.2 `OpenDisputeHold`, `ConfirmDispute`, `CloseDisputeHold` in place of the stubs, with their twins; `ReturnChange.DisputeID` and `At` and the event
- [x] 3.3 Red: `TestHeldCashDoesNotStarveTheSweep`, `TestTheSweepChecksTheHoldAgain`, `TestTheBuyerConfirmsDuringTheDispute`, `TestTimeGivenBackEndsWithTheState`, and two queries in `store/index_plan_pg_test.go` (integration). Then `noOpenReturnSQL`, `ListReportedCash`, `moveCash` with `writeCash` taken out of it
- [x] 3.4 Commit. The tests that are still red are only those that end with a ruling or a rejected dispute, and each is named in the commit message

## 4. Rulings: what a claim reserves

- [x] 4.1 Red: `TestANewReturnCannotTakeWhatIsDisputed`, `TestADisputedReturnKeepsItsValue`, `TestTheValueOfARejectedCashReturnCanBeGivenLater`, `TestOnlyADisputeHoldsTheFee`; `events/dispute_test.go` `TestASmallGoodwillRefundDoesNotStopARuling` and `store/goodwill_test.go` `TestAClaimAskedAgainAfterARejectionIsReservedOnce` in their new words (integration)
- [x] 4.2 `UndoInput.reserved` with the awards of the holds, `AwardLimit` through it (an earlier hold reserves its stored goods and shipping for a claim of any kind, its units leave only `Free`: `TestTheLimitOfAnAwardReservesWhatAnEarlierHoldStores` stays green), `UndoAsk.At`; `goodwillReserves` goes; the twin in `store/fake/return.go`. The property tests `return_property_test.go`, `undo_property_test.go` and `undo_quote_property_test.go` stay green and get steps that hold, confirm and rule (property)

## 5. Rulings: one transaction

- [x] 5.1 Red: `store/dispute_ruling_pg_test.go` `TestEveryRulingHasItsRow` with every row of both tables of the design: a hold that staff closed, a hold closed as `cash_confirmed`, two disputed claims that are both ruled for the buyer, nothing left with a confirmed hold, and a ruling that waits, with a hold (open, old version) and without one (no row); `TestARulingEndsAHoldThatStaffClosed`, `TestARulingAfterTheConfirmedCashKeepsTheReason`, `TestARulingWithNothingLeftTellsNoDefeat`, `TestAReportDuringTheDisputeKeepsItsSevenDays` (integration)
- [x] 5.2 Red: in the same file `TestAPartIsAwarded` with 100000 and with 400000 of 429000, `TestAnAwardThatEqualsTheGoodsClosesThem`, `TestAWholeAwardGivesWhatTheClaimCanGetNow`, `TestALostDisputeStillAsksForTheCompensation`; `TestOwedCashCanBeDisputedAgainAfterThreeDays` (integration)
- [x] 5.3 `store/dispute_ruling.go` with `RuleReturn` in place of the stub; `UndoAsk.Award` and `Part` in `PlanUndo`; the twin. Both tests of 1.4 green
- [x] 5.4 Red: `store/undo_answer_test.go` `TestAnAnswerBeforeTheRulingKeepsTheQuestion`, `order/undo_ask_test.go` `TestARulingOnCashIsToldTwice` (integration). Then `next_ask_at` and `answerUndo`
- [x] 5.5 Red: `TestAnAnswerDuringADisputeDoesNotEndIt`, `TestAnAnswerAndADisputeAtOnce` (integration). Then the hold in `ApplyUndoAnswer` and `reopenUndo`
- [x] 5.6 Red: `store/cod_flags_test.go` `TestLostRulingsRaiseTheFlag`, `TestAReportAndItsRulingCountOnce` (integration). Then the two queries of the flag

## 6. Rulings: consumer

- [x] 6.1 Red: `events/dispute_contract_test.go` on the golden files of `engagement`, `ruled_part` and `ruled_whole` among them (contract); `events/dispute_test.go`, `dispute_unit_test.go` and `app/broker_test.go` on `DisputeChanged` (unit, integration); `events/dispute_loop_test.go` `TestARulingThatCannotBeCalculatedIsParked`; `TestDisputeRefundNoRemainderDeadLettered` with other returns that are decided (integration)
- [x] 6.2 `events/dispute.go`; `contracts/event_types_contract_test.go`

## 7. Queue: RPCs, lists, queue, gauge

- [x] 7.1 Red: `rpc/dispute_hold_test.go`, `rpc/dispute_hold_pg_test.go` (unit, integration). Then `rpc/dispute_hold.go`, `order/dispute_hold.go`, the rows of `rpc/errors.go` and of `refusal-reasons.json`
- [x] 7.2 Red: `rpc/undo_actions_pg_test.go` `TestAnActionIsOfferedExactlyWhenItIsAccepted` with the states of a hold and the calls of DISPUTE and CLOSE_DISPUTE_HOLD. `OpenDisputeHold` is called as the service with `order.dispute_hold` and the id of the caller. The state "unconfirmed hold, asked 1 second ago" is the one call that is accepted and not offered, and the test names it. `rpc/undo_list_test.go` with a reader of `dispute.view` and `order_money_held` (integration). Then `UndoActions`, `readerOf`, `undoFor` with `ShownDeadline`
- [x] 7.3 Red: `rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls` with `dispute.view`, `dispute.decide`, `ListOrderUndos`, which three permissions open, and `CloseDisputeHold` (integration)
- [x] 7.4 Red: `rpc/undo_work_test.go`, `rpc/undo_work_pg_test.go`, `store/undo_work_pg_test.go` `TestTheQueuesReadOnlyTheirIndexes` with the queue IN_DISPUTE; `store/dispute_metrics_test.go` (integration). Then the queue, `store/dispute_metrics.go` and its registration in `app/app.go`

## 8. Queue: accounts and gateway

- [x] 8.1 Red then green: `store/user_erasure_test.go` `TestADisputedReturnIsAnObligationOfBoth` and `TestEraseUserMasksTheNoteOfAClosedHold`. `TestStaffEndTheRuledCashOfAnErasedBuyer` sets SELLER_OWES_RULED by SQL and needs no new code (integration)
- [x] 8.2 Red: `customer_care_policy_test.go`, `policy_test.go`, `write_once_test.go`; `CloseDisputeHold` leaves `internalRPCs` of `rpc_classification_test.go` (contract). Then the forwarder and the policy

## 9. Manifests, after both lanes

- [x] 9.1 README of `order` (RPCs, moves of a return, claims on cash, consumed events, audit, tables, the gauge) and of `gateway`
- [x] 9.2 One entry per new scenario in the `FEATURES.yaml` of `order` and `gateway`, in one block; the entries of changed scenarios get their new words. The seven scenarios "Dispute units" wait for 10

## 10. After M6, when it is merged to `main`

- [x] 10.1 Take `main` in; the migration keeps the highest number; merge the blocks that both steps change by the table "Seams" of the contract, with the three exceptions of the design. Three blocks of `undo-record` are new in the delta: "A unit is returned once", "What an order gives back never passes what was paid" and "The shipping fee follows the fault"
- [x] 10.2 Red: `store/dispute_units_pg_test.go` (new) `TestHeldUnitsAreNotFree`, `TestTheUnitsOfAPartAreTakenAndNotUndone`, `TestTheLimitHoldsTheShippingOfARuling`, `TestADisputedClaimWithoutGoodsGivesGoodsOnly`, `TestADisputedClaimWithoutGoodsBlocksAReturn`, `TestADisputeThatCouldGiveOnlyTheFeeIsRefused`, `TestARulingWithAHoldWaitsForOpenClaims`; `TestARulingWaitsForAClaimThatHoldsAllGoods` of M6 stays as it is and green (integration)
- [x] 10.3 The table "After M6" of the design: `AwardLimit` and a whole award through `FullAward`, a part through the function beside it, `RefundDecision.Awarded`, held units in `Free`, the held claim in `ClaimedWithoutGoods`, a limit of 0 when open claims hold all goods; `ErrRulingWaits` in place of the refusal of M6; `undocalc` and `PlanUndo` do not change; `TestAPartIsAwarded` green again, its 400000 with 3000 of shipping; the twins
- [x] 10.4 `TestUnitsNeverPassTheLine` of M6 gets steps that hold and rule a part (property); the entries of "Dispute units" in `FEATURES.yaml`. Until this task is done M7 is not merged, if M6 is on `main`
- [x] 10.5 7 more days after the buyer's own claim (Q9). Red: three rows in `TestWhenAReturnCanBeDisputed` (before, in and after the time), and `store/dispute_units_pg_test.go` `TestAClaimThatHeldAllGoodsGivesSevenMoreDays` and `TestAClaimThatHeldAPartGivesNoTime` (integration). Then `extendDisputes`, `StageDeadline`, `ShownDeadline`, the release and the twins; the two entries in `FEATURES.yaml`

## 11. Proof

- [x] 11.1 `make check UNIT=contexts/ordering/order` and `make check UNIT=edge/gateway`, with no skipped test; again after 10
- [x] 11.2 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [x] 11.3 e2e: nothing of its own here. The five scenarios of `e2e/tests/e2e/features/order/dispute_holds.feature` and `dispute_refund.feature` are written red and proven on `dev` by the e2e lane of `disputes-in-apps`, which needs this change

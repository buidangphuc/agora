Needs `dispute-contract`. Runs beside `dispute-holds-in-order`, `disputes-hold-first`, `cash-debts` and the app lanes, in its own worktree. Owns `contexts/messaging/**` and nothing else.

## 1. Before the code

- [x] 1.1 Compare the delta block and the lines of the design with `main`, and with M6 when it is merged; copy a changed block again

## 2. Red

- [x] 2.1 `events/dispute_notices_test.go` (new): `TestEveryDisputeEventGivesTheNoticesOfTheTable` over every stage, previous stage and actor, `order_money_held` and the flags of acted and erased, comparing every parameter; `TestARulingReplacesTheNoticeOfARefund`; `TestTheEndOfADisputeRepeatsNoEarlierNotice`; `TestHeldMoneyIsNamedOnlyWhenOrderSaysSo` (unit)
- [x] 2.2 `events/dispute_notices_pg_test.go` (new): `TestADisputeIsToldOnceFromOpeningToEnd` for the nine courses of the design, each event twice; `TestBothReadersOfARulingOrNone`; `TestARulingTellsNoErasedPerson` (integration)
- [x] 2.3 `events/order_golden_test.go`: `ruled_provider` changes from 106 and 107 to 131 and 132, and `ruled_cash` from no notice to 133 and 134, in the table of `TestTheGoldenUndosOfOrderReachTheirReaders`; `TestTheGoldenDisputesOfOrderReachTheirReaders` for the golden files `return_changed_*` and `undo_progressed_*` of `order` (contract)
- [x] 2.4 `events/audience_test.go`: delete the list `notYetWritten`; `events/undo_notices_test.go`: IN_DISPUTE and SELLER_OWES_RULED in `progressTable` (unit)

## 3. Green

- [x] 3.1 `events/dispute_notices.go` with the three functions, and one call in each of `returnNotices`, `undoNotices` and `progressNotices`

## 4. Docs and proof

- [x] 4.1 `README.md`: the paragraph "Notices about money" names the codes 130 to 137, the design of `dispute-contract` and that no event of `engagement` is read; the count of features
- [x] 4.2 `FEATURES.yaml`: one entry per new scenario in one block at the end
- [x] 4.3 `make check UNIT=contexts/messaging/notification`; `go test ./contracts/...`; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 4.4 e2e belongs to `disputes-in-apps`: `e2e/tests/e2e/features/order/dispute_holds.feature` reads 130, 131 and 132 in "Disputes: A rejected return is disputed and a part is awarded", 133 and 134 in "Disputes: A ruling on reported cash holds the wallet until the buyer confirms", and 135 and 136 in "Disputes: A lost dispute ends the cash and cannot be repeated". 137 is proven by 2.2 only

## 5. At the merge with M6

Done once, by whoever merges the two, after the lanes of M7. It may change the files that "After M6" of the design names outside `contexts/messaging/**`.

- [x] 5.1 Red: `TestARulingAsksTheSellerForTheGoods` in `events/dispute_notices_test.go` (unit); `units` of 132 and 134 in `contracts/platform/notification/v1/dispute_notice_contract_test.go` (contract); both texts with and without units in `views/disputes.test.ts` of `packages/web/contract` (unit, vitest)
- [x] 5.2 Green: `units` in `rulingOnClaim`, the comments of both codes and `make proto`, `{goodsBack}` in the Vietnamese and English words
- [x] 5.3 With "After M6" of `dispute-holds-in-order`: the two golden files of a ruling carry lines, and `order_golden_test.go` compares the units (contract)
- [x] 5.4 The ruling of value 0 leaves `undoNotices`, `TestEveryUndoEventGivesTheNoticesOfTheTable` and `TestAReturnThatGivesNothingIsToldOnce`
- [x] 5.5 The three edits of the delta that the design names, the entry in `FEATURES.yaml`, `README.md`; 4.3 again, and `npm run check` of `packages/web` and the three apps

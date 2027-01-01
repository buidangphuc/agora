Needs `undo-feedback-contract`. Lanes 2, 3 and 4 run side by side and beside the services; lane 5 comes after all.

## 1. Before the lanes

- [x] 1.1 Write the spec blocks that the design names on the text of L3. Done 2027-01-01 at `8a8abd10d`
- [x] 1.2 Red then green: `UndoCard` in `packages/web/ui` (adapters are not catalogued) (component, axe); it is the last step of the words lane

## 2. Buyer

- [ ] 2.1 Red: `UndoSection.test.tsx` over all stages and actions, `page.test.tsx` with a failed read, `ReturnRequestModal.test.tsx` and `CancelDialog.test.tsx` with quotes that are late, refused and missing (component, axe)
- [ ] 2.2 Red then green: `OrderDisputeList.test.tsx` without the two sentences and the prop `returns`
- [ ] 2.3 The list, the two dialogs, the alert of a cancelled order, the link of the pay page, the badge by stage; the files that the design deletes
- [ ] 2.4 Red then green: the inbox for the audience BUYER, MONEY under "Đơn hàng", the line in the preferences

## 3. Seller

- [ ] 3.1 Red: `SellerReturns.test.tsx` over all stages and actions, `RejectReturnDialog.test.tsx`, `returnActions.test.ts`, the page test with a failed read (component, axe)
- [ ] 3.2 The tab, the dialog of a rejection, the quote in the confirmation; the join with the payment goes
- [ ] 3.3 Red then green: `notifications/page.test.tsx`, `NotificationList.test.tsx`, the count in `SellerShell.test.tsx`, the new link in `notificationLinks.contract.test.ts`

## 4. Admin

- [x] 4.1 Red: `areas.test.ts`, `middleware.areas.test.ts`, `UndoWorkView.test.tsx`, `undos/page.test.tsx`, `undos/actions.test.ts` (component, axe). Done 2027-01-01 at `03355621a`
- [x] 4.2 Area, work page, "Ghi sổ lại"; `UNDO_NOT_REPEATABLE` gets the audience `admin` in `contracts/testdata/refusal-reasons.json`, its text and its row in `refusals.contract.test.ts`. Done 2027-01-01 at `03355621a`
- [x] 4.3 Red then green: the queue of returns, the section on the order page, the goodwill form with its quote, xu written as xu, "Đã chấp nhận hoàn thiện chí". Done 2027-01-01 at `03355621a`

## 5. After the app lanes: the source test and e2e

- [ ] 5.0 `packages/web/contract/src/views/no-own-rules.test.ts` over the three merged apps: red with a planted rule, then green without it (e2e lane)
- [ ] 5.1 `matching` by code in `order_work_support.py` and every caller; no step searches a title any more. `decide_return` of `prm_rma_support.py` and of `order_service.py` sends a reason with REJECT; without it every feature that rejects a return fails in its Given step
- [ ] 5.2 The anchors and words of the design in the page objects and features
- [ ] 5.3 New scenarios: `undo_feedback.feature` (`Undo feedback: One refund reads the same online and in cash`, `Undo feedback: A rejected return is told with its reason and its deadline`), `seller_inbox.feature` (`Seller inbox: A seller hears of a cancel in the seller app`), `undo_work.feature` (`Undo work: Staff find a return that waits`, with the member signed in before the request and the audit entry as proof)
- [ ] 5.4 On `dev`: the new features, those that the design names, and those whose steps reject a return: `engagement/dispute_escalation`, `order/dispute_refund`, `frontend/dispute_cases_ui`, `admin/customer_care_team`, `order/cod_refund_claims`

## 6. Docs and proof

- [ ] 6.1 `FEATURES.yaml` and README of the three apps; `docs/legal/cau-hoi-dpo-phap-che.md:95` no longer says that the buyer has no button for the cash
- [ ] 6.2 `npm run check` in the three apps; `pytest --collect-only`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

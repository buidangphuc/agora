Needs the commit of `dispute-contract`. Lanes 1, 2 and 3 run side by side and beside the four services; lane 4 comes after all of them, except 4.1, which waits for nothing. `disputes-removals` comes after this change.

## 1. Buyer

- [x] 1.1 Red: `UndoSection.test.tsx`: `shows the escalate button when DISPUTE is allowed`, `follows the answer and not the list of disputes`, `keeps the form of a failed dispute open when the offer goes`, `keeps the steps of the cash during a dispute`, `draws the whole card when the disputes were not read` (component, axe)
- [x] 1.2 Red: `actions.test.ts` and `EscalateDisputeModal.test.tsx` with the new texts and without a defendant; `OrderDisputeList.test.tsx` `draws nothing without a dispute`; `lib/gateway/disputes.test.ts` with the exact request (component, unit)
- [x] 1.3 `UndoSection`, the form, the history, action and gateway file; `domain/allowedActions.ts` and its test go; `sellerId` goes along the way
- [x] 1.4 Red then green: `refusals.contract.test.ts` with a row DISPUTE_OPEN and DISPUTE_NOT_ALLOWED planted in the test, so that it proves the texts before `engagement` adds its rows (contract)
- [x] 1.5 `FEATURES.yaml`, README of the app; `npm run check`

## 2. Seller

- [x] 2.1 Red: `wallet/page.test.tsx` `names the part that waits for a ruled cash`, the sentence, and no line for 0; `lib/gateway/payment.test.ts` with `heldForRulings`; `actions.test.ts` with the text of `FUNDS_ON_HOLD` (component, unit, axe)
- [x] 2.2 Page, gateway view, text
- [x] 2.3 `SellerReturns.test.tsx` `keeps the report of the cash during a dispute`, `says that the money of the order is held only when the answer does` and `shows a dispute without the words of the buyer`, which also reads the sources of the app for a call about disputes. All three are green at once: nothing in the view changes. See each red once by planting the fault (component, source)
- [x] 2.4 `FEATURES.yaml`, README of the app; `npm run check`

## 3. Admin

- [x] 3.1 Red: `areas.test.ts` `a customer care member gets the dispute page and the work page`, `middleware.areas.test.ts`, `undos/page.test.tsx` `shows each right its part` with `dispute.view` (unit, component)
- [x] 3.2 Red: `UndoWorkView.test.tsx` `links a dispute to its case and an unannounced one to none`, `looks for a dispute before a hold is closed`, `closes a hold once with its note`, and the control in `keeps the text of a refused act when its row goes`; `undos/actions.test.ts` `asks for dispute.decide`, `closes no hold that has a dispute`, `claims nothing when a hold is not closed`; `lib/gateway/disputes.test.ts` `listOrderDisputes never reads a failure as no dispute` (component, unit, axe with the dialog in each of its four states)
- [x] 3.3 Area, page, `canCloseHold` in the three pages, link, `CloseHoldControl` with `useHeldDispute`, both actions, `closeDisputeHold` and `listOrderDisputes` in the gateway files
- [x] 3.4 Red: `domain/award.test.ts`; `DisputeCasesPanel.test.tsx` for age, award, fixed award, confirmation with and without the sentence about the whole, `offers only the end of a case that is settled`, `opens the dispute to rule on it`, `requires a ruling`; `domain/allowedActions.test.ts` with a settled case; `dispute/actions.test.ts` `names the limit of a refused award` and the award of 0 elsewhere; `disputes/page.test.tsx` `shows the card of the disputed return above the form`, `a failed read of the card keeps the form` (unit, component, axe with the card and the confirmation)
- [x] 3.5 Page, panel, action and gateway file; `needsRuling` goes with its tests
- [x] 3.6 Red then green: `refusals.contract.test.ts` with both reasons and the first test as in the design (contract)
- [x] 3.7 `FEATURES.yaml` (the entries of the scenarios that go, and the new ones), README rows of both pages; `npm run check`
- [ ] 3.8 Only when `seller-money-in-admin-app` of M8 is on `main` before this merge: red then green, `wallets/page.test.tsx` `names the part that waits for a ruling`, then the line below "Đang giữ" (component, axe). Else M8 does it with its task 3.6

## 4. Alerts and e2e

- [x] 4.1 Red then green: `test_dispute_alerts.py` `test_each_alert_fires_alone`, `test_without_a_waiting_dispute_nothing_fires`, `test_the_runbook_names_each_alert`; the group in both rule files; the runbook (integration, promtool)
- [x] 4.2 The support files of section 6 of the design, the fixture that ends disputes, the changed steps of `dispute_cases_ui` and `dispute_access`
- [ ] 4.3 Red on the plain contract commit, then green on the merged branch: `order/dispute_holds.feature` with its five scenarios (written, not run: the order service is not built on this branch; green waits for `dev`, task 4.6)
- [x] 4.4 `covered_by` of the scenarios in `FEATURES.yaml` of the owners: the first in `apps/admin` and `apps/buyer`, the second in `payment`, the third and fourth in `order`, the fifth in `engagement`; one owner per scenario, the others name it in `notes`
- [x] 4.5 `pytest --collect-only`; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 4.6 After the merge, on `dev`: the features that the design lists
- [x] 4.7 Search the main specs for each sentence that this change removes ("Yêu cầu trả hàng này chưa thể khiếu nại", "hệ thống không hoàn tiền", "hết hạn trả hàng"); a hit outside the deltas gets its delta

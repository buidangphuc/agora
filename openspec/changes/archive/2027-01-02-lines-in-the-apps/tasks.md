Needs `return-lines-contract`. Lanes 1, 2 and 3 run side by side and beside the services; lane 4 comes after all. Files: design of `return-lines-contract`, "Who owns which files".

## 1. Buyer

- [x] 1.1 The texts of CLAIMED_WITHOUT_GOODS, RETURN_UNITS_TAKEN, REQUEST_KEY_TAKEN and NOTHING_TO_RETURN in `refusals.ts`; merged before lane O, whose table asks for them
- [x] 1.2 Red: `ReturnRequestModal.test.tsx` with both kinds, a blocked return, every reason, units, late, refused and missing quotes, missing fields, limits after a refusal, one key for one content until the request arrived (component, axe, 375 px); `page.test.tsx` `keeps the open return form and its key` for an order and for undos that cannot be read
- [x] 1.3 The form above the page, `ClaimContent`, the action with its `unknown` answer; `RETURN_REASONS` goes
- [x] 1.4 Red then green: lines and titles in `UndoSection.test.tsx`; the line about the window in `OrderDetailView.test.tsx`, which holds for both kinds

## 2. Seller

- [x] 2.1 The text of GOODS_BACK_RECORDED in `refusals.ts`; merged before lane O
- [x] 2.2 Red: `GoodsBackDialog.test.tsx`, `SellerReturns.test.tsx` with the new action in every stage and with both kinds, `returnActions.test.ts` (component, axe)
- [x] 2.3 The dialog, the action, the shipping line of the refund dialog, the neutral words with the tests that hold the old ones

## 3. Admin

- [x] 3.1 Red: `UndoWorkView.test.tsx`, `ReturnQueueView.test.tsx` and the order page with lines, without titles for `refund.view`, with the reason and the note (component, axe)
- [x] 3.2 The column "Yêu cầu" at every width, the fee, the neutral words with the tests that hold the old ones, the reason, the variant, `UndoControls` by name
- [x] 3.3 Red then green: a lost answer by `mayHaveArrived` in buyer and seller; the confirmations of a claim worth nothing; the request source label; the sentence of the ruling confirmation

## 4. After the lanes: source test, e2e and docs

- [x] 4.1 `no-own-rules.test.ts` with the three patterns: red with a planted rule each, then green without them
- [x] 4.2 `prm_rma_support.py` with `request_units`, `order_service.py` and every caller; the four older scenarios of the design with `test_undo_feedback.py`, `xu_refunds_steps.py`, `xu_settlement_steps.py`, `orders_ui_steps.py` and `order_detail_page.py`; `pytest e2e/unit` and `--collect-only`
- [x] 4.3 `return_lines.feature`: `Return lines: One of two units comes back and is on sale again` (the buyer claims in the browser, the seller approves, refunds and answers 1, the stock through the gateway is one higher and the buyer reads the line) and `Return lines: A parcel that never came is refunded without goods` (through the gateway, online, for all goods without the shipping fee; a return on the same order is refused with `CLAIMED_WITHOUT_GOODS`, the payment reads PARTIALLY_REFUNDED and the seller is asked nothing about the stock)
- [x] 4.4 Search the apps, the services and the e2e suite for what went: a request without a kind or a key, `RETURN_REASONS`, the amount 0 for "all that is left", and every text that the step changed (titles of 103 to 105, toasts, errors of the form). Nothing is left of it
- [x] 4.5 `plans/money-flows/plan.md`: blocks "As built (M6)" in sections 5, 7, 11 and 12 with the deviations; `docs/adr/0029` (point 2 and the stock), `docs/adr/0008` (units come back in parts); `plans/money-flows/run/wave-6.md`; the point about returned units in the stock report in `BACKLOG.md`, and one about the nightly check of the kept shipping fee when `order_zero` in the specification of M8 does not have it
- [x] 4.6 One entry per scenario in the `FEATURES.yaml` of the three apps; their READMEs
- [ ] 4.7 `npm run check` and `next build` of the three apps; the form and the dialog opened once in a browser at 375 px and on a desktop; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 4.8 On `dev`: `order/{return_lines,return_refund_settlement,undo_feedback,cash_refund,direct_refund,dispute_refund,cod_refund_claims,goodwill_refund}`, `seller/{return_refund_ui,stock_report}`, `frontend/{orders_ui,dispute_cases_ui}`, `engagement/dispute_escalation`, `analytics/net_order_facts`, `payment/{xu_refunds,cod_platform_share}`, `referral/referral_reward`, `admin/{undo_work,order_team}`

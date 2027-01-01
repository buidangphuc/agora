## 1. Words in one table

- [x] 1.1 Red tests: the sets of the label table, unknown values, the English order state, the card title, the tab of decided returns
- [x] 1.2 `packages/web/contract`: the sets; order, return, payment and ledger words read from them
- [x] 1.3 `apps/admin`, `apps/seller`, `apps/buyer` and the template read the words; views carry codes
- [x] 1.4 `FEATURES.yaml` of `admin`, `seller`, `buyer` and `contracts`
- [x] 1.5 `npm run check` of `packages/web` and the four apps, `python tools/ci/parts.py repo`, `openspec validate money-words-in-one-table --strict`
- [ ] 1.6 After the deploy to `dev`: `frontend/{order_lifecycle_ui,orders_ui,checkout_coherence_ui,ui_payment_result}`, `seller/{payout_hold,return_refund_ui}`, `admin/payout_queue`, `payment/provider_refund`, `order/goodwill_refund` (e2e)

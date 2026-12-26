## 1. Tests first

- [x] 1.1 e2e scenario of the disputed settlement; the flag is proven by the tests of `order`
- [x] 1.2 Red tests of `order`, `notification`, `payment`, `analytics`, the gateway, the contract and the two apps

## 2. Contract

- [x] 2.1 `ReturnSettledOutside`, the two flag RPCs, the comment of `can_escalate`, the audit action

## 3. Order service

- [x] 3.1 Migration 0005, `status_changed_at`, the new rule of `can_escalate`
- [x] 3.2 The fact of a settlement outside
- [x] 3.3 The count and the flag, its settings, list and resolve
- [x] 3.4 Obligations and erasure

## 4. Other services and apps

- [x] 4.1 Notification to the buyer
- [x] 4.2 Gateway routes and policy
- [x] 4.3 Buyer: button, modal and note on cash
- [x] 4.4 Admin: tab, decision dialogs and confirm text

## 5. Docs

- [x] 5.1 READMEs and `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 e2e `test_cod_refund_claims.py`, `test_dispute_cases_ui.py`, `test_order_dispute_refund.py`, `test_prm_rma_return_refund_ui.py`

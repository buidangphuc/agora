## 1. Tests first

- [x] 1.1 e2e scenarios of the disputed settlement and of the flag
- [x] 1.2 Red tests of `order`, `notification`, `payment`, `analytics`, the gateway, the contract and the two apps

## 2. Contract

- [ ] 2.1 `ReturnSettledOutside`, the two flag RPCs, the comment of `can_escalate`, the audit action

## 3. Order service

- [ ] 3.1 Migration 0005, `status_changed_at`, the new rule of `can_escalate`
- [ ] 3.2 The fact of a settlement outside
- [ ] 3.3 The count and the flag, its settings, list and resolve
- [ ] 3.4 Obligations and erasure

## 4. Other services and apps

- [ ] 4.1 Notification to the buyer
- [ ] 4.2 Gateway routes and policy
- [ ] 4.3 Buyer: button, modal and note on cash
- [ ] 4.4 Admin: tab, decision dialogs and confirm text

## 5. Docs

- [ ] 5.1 READMEs and `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 e2e `test_cod_refund_claims.py`, `test_dispute_cases_ui.py`, `test_order_dispute_refund.py`, `test_prm_rma_return_refund_ui.py`

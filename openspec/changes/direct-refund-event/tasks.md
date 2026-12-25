## 1. Tests first

- [x] 1.1 `order/direct_refund.feature` with its steps
- [x] 1.2 Red tests of the contract, `payment`, `order`, `analytics`, `notification` and the seller app

## 2. Contract

- [x] 2.1 `PaymentRefunded`, `OrderRefundRecorded`, two fields of `OrderCancelled`, `Order.direct_refunded_amount`

## 3. Services

- [x] 3.1 `payment`: the outbox row in the transaction of the refund
- [x] 3.2 `order`: migration 0007, the consumer, the recorded refund and its event
- [x] 3.3 `order`: the returnable remainder, the running sum of `ReturnRefunded` and the sold count
- [x] 3.4 `analytics` and `notification`

## 4. Seller app

- [x] 4.1 The refund on the order detail

## 5. Docs

- [x] 5.1 ADR-0009 addendum, context map, READMEs, `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 e2e `test_direct_refund.py`, `test_net_order_facts.py`, `test_prm_rma_return_refund_settlement.py`, `test_admin_refund_audit.py`

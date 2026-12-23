## 1. Code track (team-promotion)

- [x] 1.1 Red tests: first plan retry, plan switch after a lost reply or commit, renewal after a plan, cancel or price change
- [x] 1.2 Commit the subscription row before the locked transaction (scenario: A first-time seller's retry is not charged twice)
- [x] 1.3 Migration `0014_subscription_charge_attempt` and attempt access in the store and its fake
- [x] 1.4 `Subscribe` and the renewal sweep record, resolve and settle the attempt
- [x] 1.5 README and FEATURES.yaml
- [x] 1.6 `Subscribe` resolves an open attempt when the request itself needs no charge

## 2. Contract (team-payment)

- [x] 2.1 Test for the unpayable amount (scenario: An unpayable amount is rejected and tells a booked reference from a free one)

## 3. Verification

- [x] 3.1 `openspec validate subscription-charge-attempt --strict` and `spec_sync.py subscription-charge-attempt --strict`

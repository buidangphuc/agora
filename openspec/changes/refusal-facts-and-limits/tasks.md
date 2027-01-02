## 1. Reasons and public metadata

- [x] 1.1 A reason or an allowed cause for each state and limit refusal
- [x] 1.2 Red then green: `metadata` per row and the contract test that reads the services
- [x] 1.3 Red then green: the gateway list against the table, FEATURES entries

## 2. Field limits

- [x] 2.1 `field-limits.json`, one test per service, typed constants in `packages/web/contract`, which takes in `payment-limits.json`, delta and FEATURES entries

## 3. Text check

- [x] 3.1 One `textcheck` package in `packages/go/pkg`
- [ ] 3.2 A person deletes the old `contexts/shop/shop/internal/textcheck` and `contracts/testdata/payment-limits.json`

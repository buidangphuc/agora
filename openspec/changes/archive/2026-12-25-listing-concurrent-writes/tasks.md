## 1. Admin edit

- [x] 1.1 Red test: an admin edit that races a ban or a seller hold keeps the locked status
- [x] 1.2 The admin write is conditional on the loaded status and `updated_at`

## 2. Stock events

- [x] 2.1 Red tests: a variant release and a sweep announce the committed base stock, and the sweep locks listings in id order
- [x] 2.2 Release and sweep lock the listing rows first

## 3. Verification

- [x] 3.1 FEATURES.yaml entries, README, `openspec validate --strict`, `spec_sync.py --strict`

## 1. Browser event queue

- [x] 1.1 Red test: a buffer over 100 events or 64 KiB leaves in requests the collector accepts
- [x] 1.2 Split the flush in `packages/web/analytics/src/queue.ts`

## 2. Flash-sale stock

- [x] 2.1 Red test: a failed lookup keeps the last known stock
- [x] 2.2 `getFlashSaleStock` lets the failure through

## 3. Whole dong amounts

- [x] 3.1 Red tests: seven amounts of the server actions and the messages of the forms
- [x] 3.2 Validation in the listing, combo and ad forms and actions

## 4. Verification

- [x] 4.1 `openspec validate --strict`, `spec_sync.py --strict`, FEATURES.yaml entries

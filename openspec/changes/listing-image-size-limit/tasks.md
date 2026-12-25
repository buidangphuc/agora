## 1. E2E track

- [x] 1.1 Scenario `Image upload: Only the announced size is stored` in `listing/image_upload.feature`; `listing_service.py` sends the size

## 2. Contract

- [x] 2.1 Red contract test, then `size_bytes` in `GetImageUploadUrlRequest`

## 3. Code track (listing)

- [x] 3.1 Red tests: both ends of the limit, the signed headers, another length and no length on a real MinIO
- [x] 3.2 The limit and the signed `content-length`

## 4. Code track (seller)

- [x] 4.1 Red tests: the size on the wire, the server action, the listing form, the shop banner
- [x] 4.2 One size rule for both forms and the server action

## 5. Specs and docs

- [x] 5.1 `FEATURES.yaml` of listing and seller, the READMEs
- [x] 5.2 `openspec validate --strict` and `spec_sync.py --strict`

## 6. Verification

- [ ] 6.1 Suites of the units and the local gate
- [ ] 6.2 The e2e scenario on the integrated stack

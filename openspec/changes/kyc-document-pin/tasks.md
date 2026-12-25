## 1. E2E track

- [x] 1.1 Scenario `A document replaced after the submission cannot be approved` in `verification/kyc_documents.feature`

## 2. Code track (verification)

- [x] 2.1 Red tests: replaced, missing and one of three documents, a storage outage, a swap during the approval, no ETag
- [x] 2.2 Red test on a real MinIO with the encryption of the compose init job
- [x] 2.3 `etag` from the storage into `kyc_documents`, migration `0002_document_etag`
- [x] 2.4 The document link and the approval compare the ETag

## 3. Code track (admin)

- [x] 3.1 Red tests: the reason on the wire, the actions, the row after a refused view and a refused approval
- [x] 3.2 The row shows the change and offers only the rejection

## 4. Specs and docs

- [x] 4.1 `FEATURES.yaml` of verification and admin, the two READMEs, the comments of `verification.proto`
- [x] 4.2 `openspec validate --strict` and `spec_sync.py --strict`

## 5. Verification

- [x] 5.1 Suites of the units and the local gate
- [ ] 5.2 The e2e scenario on the integrated stack

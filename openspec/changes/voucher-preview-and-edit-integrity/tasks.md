## 1. Code track (team-promotion)

- [x] 1.1 Red tests for the service preview, the purge and the voucher update
- [x] 1.2 Route every `preview:` id to validate-only (scenario: A service preview leaves no trace)
- [x] 1.3 Daily purge of old holds (scenario: Old released and expired unbound holds are purged)
- [x] 1.4 One UPDATE for voucher edits (scenario: A failed update of several fields changes none)
- [x] 1.5 README and FEATURES.yaml

## 2. Verification

- [x] 2.1 `openspec validate voucher-preview-and-edit-integrity --strict` and `spec_sync.py voucher-preview-and-edit-integrity --strict`

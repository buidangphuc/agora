## 1. Tests first

- [x] 1.1 `reason_test.go`: detail on the wire, cause logged once, rule without a reason unchanged, half-set reason rejected

## 2. Change

- [x] 2.1 `Reason` and `Domain` on `grpcx.Rule`, the `ErrorInfo` detail and the log record

## 3. Release v1.2.0

- [x] 3.1 README, CHANGELOG and release tests
- [x] 3.2 `platform-core/FEATURES.yaml` entries

## 4. Verification

- [x] 4.1 `openspec validate error-rule-reasons --strict`, `spec_sync.py error-rule-reasons --strict`
- [x] 4.2 `ci_local.sh specs features repo`

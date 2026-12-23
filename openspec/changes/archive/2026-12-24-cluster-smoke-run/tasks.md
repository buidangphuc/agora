## 1. Code

- [x] 1.1 Red tests: the smoke script and the forecast store of the cluster
- [x] 1.2 Smoke script, make targets and `FORECAST_REDIS_URL`
- [x] 1.3 Buyer journey without an admin and without the warehouse file
- [x] 1.4 READMEs and FEATURES.yaml

## 2. Verification

- [x] 2.1 `infra/gitops/tests` green; the smoke set collects five scenarios
- [x] 2.2 `openspec validate cluster-smoke-run --strict` and `spec_sync.py cluster-smoke-run --strict`

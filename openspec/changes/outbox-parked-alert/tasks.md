## 1. Settings

- [x] 1.1 Red test: every unit with an outbox has the telemetry settings in compose
- [x] 1.2 The settings of the seven services, and their entry in `local-only-keys.yaml`

## 2. Rules

- [x] 2.1 Red tests: compose loads the rules, both copies are equal, `OutboxRowsParked`
- [x] 2.2 The rule file, the mount, the cluster copy and the alert

## 3. Docs and verification

- [x] 3.1 `docs/runbooks/alerts.md`
- [x] 3.2 `promtool check rules`, tests of `infra/observability` and `infra/gitops`, `test_gitops_ga4.py`
- [ ] 3.3 By hand on a feature env with the observability profile: a listing event over the broker limit is parked, the alert fires, the command requeues the row and the alert resolves

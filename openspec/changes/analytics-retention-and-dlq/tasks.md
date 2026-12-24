## 1. Code track (packages/go)

- [x] 1.1 Red tests: only the named records go to the dead-letter topic, a failed write commits nothing, a wrong index
- [x] 1.2 `consume.PartialError` in the batch consumer, README and CHANGELOG

## 2. Code track (analytics)

- [x] 2.1 Red tests: retention in the table, the export and at start; the setting
- [x] 2.2 `Writer.PurgeTracking`, `TRACKING_RETENTION_MONTHS` and the daily job
- [x] 2.3 Red tests: late event, simultaneous write and erasure, restart, the Kafka path
- [x] 2.4 `ga4_relay_erased` in the relay's store
- [x] 2.5 Red tests: undecodable records of both batch consumers
- [x] 2.6 The two batch handlers name undecodable records; the listing consumer uses the redacting producer

## 3. Code track (web, gitops)

- [x] 3.1 Red tests: the shared table of cookie values, the cleared id, the relay secret
- [x] 3.2 `parseConsent`, `AnalyticsProvider`, the relay manifest and the Vault seed

## 4. Specs and docs

- [x] 4.1 FEATURES.yaml of `analytics`, `contracts`, `buyer` and `gitops`; the analytics README
- [x] 4.2 `openspec validate --strict` and `spec_sync.py --strict`

## 5. Verification

- [ ] 5.1 Suites of the touched units and the local gate
- [ ] 5.2 On a feature env: a 14 month old row is gone after a restart and an export, and a corrupt record of each topic is on
  its dead-letter topic while later records are stored

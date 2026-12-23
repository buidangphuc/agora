## 1. Tests first

- [x] 1.1 `outage_test.go`: broker stopped between handling and commit, transient commit and dead-letter errors, shutdown during a retry, deleted topic, log level

## 2. Change

- [x] 2.1 Retry transient commit and dead-letter errors in both consumers
- [x] 2.2 `Check` on both consumers
- [x] 2.3 Drop a commit for a missing topic after 20 s; log at ERROR after the tenth attempt
- [x] 2.4 Limit the DLQ failure scenarios of team-engagement and team-domain to errors that are not transient

## 3. Docs

- [x] 3.1 README and CHANGELOG ("Unreleased")
- [x] 3.2 `platform-core/FEATURES.yaml` entries

## 4. Verification

- [x] 4.1 `openspec validate consumer-broker-outage --strict`, `spec_sync.py consumer-broker-outage --strict`
- [x] 4.2 `ci_local.sh specs features repo`

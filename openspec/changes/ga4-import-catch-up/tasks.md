## 1. Code track (analytics)

- [x] 1.1 Red tests: the trigger on the metrics address, the CLI without `METRICS_ADDR`, the refused settings
- [x] 1.2 `GA4_IMPORT_TRIGGER_ADDR`, its own listener, the CLI
- [x] 1.3 Red tests: missing days, a failed day, a restart after a downtime, today and later dates
- [x] 1.4 `Importer.MissingDays`, `Importer.CatchUp` and the hourly pass
- [x] 1.5 A time limit for each day of a pass, with a red test of a source that hangs

## 2. Manifests

- [x] 2.1 A check that port 9110 is in no Service and no container port

## 3. Specs and docs

- [x] 3.1 The analytics README, the example environment file and FEATURES.yaml
- [x] 3.2 `openspec validate --strict` and `spec_sync.py --strict`

## 4. Verification

- [x] 4.1 Suites of the unit and the local gate
- [ ] 4.2 On a feature env with `ga4-fixture.override.yaml`: `tracking/ga4_export_import.feature`, then a fixture for the day
  before yesterday is imported after a restart without the CLI

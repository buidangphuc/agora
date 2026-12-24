## 1. Code track (featurestore)

- [x] 1.1 Red tests: no per-user row without consent, later activity only, the 13 month limit, a run after every user withdrew
- [x] 1.2 `user_activity@v3` and `user_preferences@v2`; the replaced definitions and their lock entries are deleted
- [x] 1.3 The row count gate skips views keyed by user
- [x] 1.4 A warning when a user view loses all its rows

## 2. Code track (recsys, infra)

- [x] 2.1 Red tests: the default paths against the registry, no repeated path in compose and the CronJob
- [x] 2.2 The new defaults and stage versions; the comments in `ai`
- [x] 2.3 Compose and the CronJob use the defaults
- [x] 2.4 The CVR ranker is deleted

## 3. E2E track (e2e)

- [x] 3.1 One module with the versions for drivers and steps; consented beacons
- [x] 3.2 [e2e] capability: recommendations scenario: `A buyer who refused personalisation has no user features`
- [x] 3.3 [e2e] capability: feature-materialization scenario: `A paid order becomes a user feature`

## 4. Specs and docs

- [x] 4.1 Deltas, FEATURES.yaml of `featurestore` and `recsys`, both READMEs
- [x] 4.2 `openspec validate --strict` and `spec_sync.py --strict`

## 5. Verification

- [x] 5.1 `featurestore/*.feature` and `analytics/user_erasure_stores.feature` green on a feature env

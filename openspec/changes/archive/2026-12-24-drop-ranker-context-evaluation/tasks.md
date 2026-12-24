## 1. Code track (recsys)

- [x] 1.1 Red tests: a promotable run fits two models; session columns change neither the report nor the model
- [x] 1.2 Delete the session-context evaluation from `stage.py` and `training.py`, and its tests
- [x] 1.3 FEATURES.yaml, floor and README, with the conditions for a later version

## 2. Verification

- [x] 2.1 Same model and metrics as before for one fixed dataset
- [x] 2.2 `make compile lint check-env test-host eval` green in `recsys`
- [x] 2.3 `openspec validate drop-ranker-context-evaluation --strict` and `spec_sync.py drop-ranker-context-evaluation --strict`

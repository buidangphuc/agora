## 1. Code track (finetune)

- [x] 1.1 Red tests for the absent modules, commands and files (scenarios: The serving half is gone; The serving commands are gone)
- [x] 1.2 Delete the serving code, its config, commands, paths, image and environment templates
- [x] 1.3 Drop the dependencies that only it used, then `uv lock`
- [x] 1.4 README, docs and FEATURES.yaml

## 2. GitOps track

- [x] 2.1 Red manifest test, then `suspend: true` on the CronJob (scenario: The schedule is suspended)

## 3. Verification

- [x] 3.1 The finetune suite, the GitOps tests and `test_pft_import.py`
- [x] 3.2 The dependency scan of the lock reports no HIGH or CRITICAL finding, and the image builds
- [x] 3.3 `openspec validate trim-finetune-serving --strict` and `spec_sync.py trim-finetune-serving --strict`

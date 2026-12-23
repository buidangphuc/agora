## 1. Code track (finetune)

- [ ] 1.1 Red tests for the absent modules, commands and files (scenarios: The serving half is gone; The serving commands are gone)
- [ ] 1.2 Delete the serving code, its config, commands, paths, image and environment templates
- [ ] 1.3 Drop the dependencies that only it used, then `uv lock`
- [ ] 1.4 README, docs and FEATURES.yaml

## 2. GitOps track

- [ ] 2.1 Red manifest test, then `suspend: true` on the CronJob (scenario: The schedule is suspended)

## 3. Verification

- [ ] 3.1 The finetune suite, the GitOps tests and `test_pft_import.py`
- [ ] 3.2 The dependency scan of the lock reports no HIGH or CRITICAL finding, and the image builds
- [ ] 3.3 `openspec validate trim-finetune-serving --strict` and `spec_sync.py trim-finetune-serving --strict`

## 1. One settings file

- [x] 1.1 `services/<svc>.yaml`, `envs/local.yaml`, `envs/e2e.yaml`, `envs/staging/`; chart renders `global.env` in the container and the migrate Job
- [x] 1.2 ApplicationSet with a git files generator; inline Applications, prod overlays and unused staging files deleted; preview ApplicationSet updated
- [x] 1.3 `helm template` before and after for every service, locally, in staging and in the preview: only the listed differences

## 2. Agreement

- [x] 2.1 `test_config_agreement.py` red on the missing keys and topics, then the keys, Vault names and topics added
- [x] 2.2 `test_audit_wiring_manifests.py` red on the missing callers, then `allowFrom` completed from `contexts.yaml`
- [x] 2.3 Hand-kept lists in the manifest tests read from the files

## 3. Images

- [x] 3.1 `images.sh` replaces the two scripts and `services.map`; dry-run test

## 4. Documents

- [x] 4.1 READMEs, runbooks, release skill, scaffold skill, `FEATURES.yaml`

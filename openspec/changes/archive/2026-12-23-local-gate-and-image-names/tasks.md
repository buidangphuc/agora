## 1. Gate

- [x] 1.1 Compare each workflow job with `ci_local.sh` and add what is missing
- [x] 1.2 The tests that read a workflow file read `ci_local.sh`
- [x] 1.3 Delete `.github/workflows`

## 2. Images

- [x] 2.1 `agora-<unit>` in the chart, the environment files, the scripts and `agora_env.py`
- [x] 2.2 `helm template` before and after: only image names differ

## 3. Docs and verification

- [x] 3.1 `docs/asdlc/ci.md`, READMEs, `FEATURES.yaml`
- [x] 3.2 `openspec validate local-gate-and-image-names --strict`, `spec_sync.py local-gate-and-image-names --strict`

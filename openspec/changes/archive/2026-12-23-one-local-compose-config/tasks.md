## 1. Tests first

- [x] 1.1 `test_repo_doctor.py` red on a duplicate host port, then the lint

## 2. Change

- [x] 2.1 Anchors, defaults deleted, topic file, `observability` profile
- [x] 2.2 `standing.yaml` as the default of `agora_env.py`; the overlays it replaces deleted
- [x] 2.3 `preview.yaml` as the overlay of `agora_env.py preview up`
- [x] 2.4 `docker compose config` before and after for every profile and overlay: only the intended differences

## 3. Docs

- [x] 3.1 READMEs, AGENTS.md, `FEATURES.yaml`

## 4. Verification

- [x] 4.1 `openspec validate one-local-compose-config --strict`, `spec_sync.py one-local-compose-config --strict`
- [x] 4.2 `ci_local.sh specs features repo`

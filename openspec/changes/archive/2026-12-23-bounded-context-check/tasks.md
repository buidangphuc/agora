## 1. Tests first

- [x] 1.1 `test_repo_doctor.py`: unit without a context, undeclared compose and `team-ai` upstreams, unused call, invalid map, map against the deployment; `test_units.py`: floor

## 2. Change

- [x] 2.1 `units.yaml`, `CONTEXT_MAP.md` and ADR-0020
- [x] 2.2 `repo_doctor.py` checks the map and the calls; `units.py --check` checks the floor
- [x] 2.3 `AGENTS.md`, `CODEOWNERS`, `README.md`, `docs/ONBOARDING.md`, `docs/asdlc/`

## 3. Verification

- [x] 3.1 `openspec validate bounded-context-check --strict`, `spec_sync.py bounded-context-check --strict`
- [x] 3.2 `ci_local.sh specs features repo tests-asdlc`

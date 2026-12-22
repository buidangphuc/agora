## 1. Rule and tests

- [x] 1.1 `test_repo_doctor.py`: second proto file, wrong codegen input; `repo_doctor.py` checks both
- [x] 1.2 ADR-0021 supersedes ADR-0001

## 2. Pilot

- [x] 2.1 `team-order` generates from the source; vet and full test suite
- [x] 2.2 `team-ai`: `gen_proto.py`, Dockerfile, compose; pytest and one image build

## 3. Other units

- [x] 3.1 The other 15 Go services; vet and full test suite each
- [x] 3.2 The three frontend apps; `npm run check` each
- [x] 3.3 Delete every `team-*/proto` directory; `git ls-files 'team-*' | grep -c '\.proto$'` prints 0

## 4. Shared tooling

- [x] 4.1 `wire_gates_test.sh` and `consumer_codegen_test.sh` replace the copy scripts; `sync-proto.sh` is deleted
- [x] 4.2 `agora_env.py`, `red_first.sh`, CI path filters, `platform-e2e` support files, service templates
- [x] 4.3 READMEs, `AGENTS.md`, skills, `FEATURES.yaml` notes

## 5. Verification

- [x] 5.1 `openspec validate one-proto-source --strict`, `spec_sync.py one-proto-source --strict`
- [x] 5.2 `ci_local.sh specs features repo proto tests-asdlc`

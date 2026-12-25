## 1. Chart and dev

- [x] 1.1 `secrets.enabled` reads `<service>-env`; the Vault resources, `existingSecret`, the `Rollout` and the `AnalysisTemplate` are gone
- [x] 1.2 `dev` and `dev-secrets.sh` use `<service>-env`; a test runs the script against a faked cluster
- [x] 1.3 `secrets.keys` in the settings of each service, compared with the code

## 2. Delete the old stack

- [x] 2.1 `infra/gitops/apps`, the root Application, `envs/local.yaml`, `envs/staging`, `platform/vault-config`, `platform/backup`
- [x] 2.2 `images.sh`, `smoke.sh`, `rollback.sh` and their Make targets
- [x] 2.3 Tests, the release routing and the floor follow

## 3. Documents

- [x] 3.1 READMEs, runbooks, the release documents, the skills and the triage agent
- [x] 3.2 `infra/gitops/platform/README.md` names the folders that nothing deploys
- [x] 3.3 `FEATURES.yaml` entries of the owning units

## 4. Archive

- [x] 4.1 In the commit that archives this change, remove `backup-dr` from the `specs` of `gitops` in `units.yaml`: the archive deletes `openspec/specs/backup-dr`, and `repo_doctor.py` fails for a spec without a directory

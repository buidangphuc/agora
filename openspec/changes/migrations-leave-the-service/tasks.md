## 1. Shared base

- [x] 1.1 [unit] Red tests: owner role, rights of the service role, runner, own database per test, selection by `units.py`
- [x] 1.2 Bootstrap with three roles, `packages/go/cmd/migrate`, `infra/docker/migrations.Dockerfile`, `testkit`, `units.py`, `units.yaml`

## 2. Pilot

- [x] 2.1 `audit`: SQL moved, command removed, tests on the service role, image run against a bootstrapped Postgres

## 3. The other units, each with `TestMigrationFolder` in `internal/store`

- [ ] 3.1 `identity`, `verification`
- [ ] 3.2 `listing` (`TestMigrateUpBuildsV1Outbox` becomes `TestMigrationsBuildV1Outbox`), `search`
- [ ] 3.3 `order`
- [ ] 3.4 `payment`
- [ ] 3.5 `promotion`, `referral`
- [ ] 3.6 `engagement`
- [ ] 3.7 `chat`, `notification`
- [ ] 3.8 `eval`: roles, grants and the password marker leave the SQL

## 4. Platform. Test names are fixed by the VERIFIED BY lines of the delta specs

- [ ] 4.1 [unit] Cluster: Postgres manifest, chart, service files, generated passwords
- [ ] 4.2 [unit] `deploy.py`: migration image per context, wait for it
- [ ] 4.3 [unit] Compose, `agora_env.py`, `repo_doctor.py`, `make migrate`
- [ ] 4.4 [unit] `tools/asdlc/sql_check.py` in the `repo` job: own rules, and Squawk on added files

## 5. Final gates and documents

- [ ] 5.1 [unit] `tools/asdlc/tests/test_migrations_leave_the_service.py`
- [ ] 5.2 ADR-0016, runbook, READMEs, skills, feature manifests, floor, plan

## 6. Proof

- [ ] 6.1 Release on kind: roles, separate credential, SQL-only release, failing migration, restart of Postgres
- [ ] 6.2 Full e2e on a fresh compose environment

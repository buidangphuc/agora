## 1. Shared base

- [x] 1.1 [unit] Red tests: owner role, rights of the service role, runner, own database per test, selection by `units.py`
- [x] 1.2 Bootstrap with three roles, `packages/go/cmd/migrate`, `infra/docker/migrations.Dockerfile`, `testkit`, `units.py`, `units.yaml`

## 2. Pilot

- [x] 2.1 `audit`: SQL moved, command removed, tests on the service role, image run against a bootstrapped Postgres

## 3. The other units, each with `TestMigrationFolder` in `internal/store`

- [x] 3.1 `identity`, `verification`
- [x] 3.2 `listing` (`TestMigrateUpBuildsV1Outbox` becomes `TestMigrationsBuildV1Outbox`), `search`
- [x] 3.3 `order`
- [x] 3.4 `payment`
- [x] 3.5 `promotion`, `referral`
- [x] 3.6 `engagement`
- [x] 3.7 `chat`, `notification`
- [x] 3.8 `eval`: roles, grants and the password marker leave the SQL

## 4. Platform. Test names are fixed by the VERIFIED BY lines of the delta specs

- [x] 4.1 [unit] Cluster: Postgres manifest, chart, service files, generated passwords
- [x] 4.2 [unit] `deploy.py`: migration image per context, wait for it
- [x] 4.3 [unit] Compose, `agora_env.py`, `repo_doctor.py`, `make migrate`
- [x] 4.4 [unit] `tools/asdlc/sql_check.py` in the `repo` job: own rules

## 5. Final gates and documents

- [x] 5.1 [unit] `tools/asdlc/tests/test_migrations_leave_the_service.py`
- [x] 5.2 ADR-0016, runbook, READMEs, skills, feature manifests, floor, plan

## 6. One initial migration per database

- [x] 6.1 [unit] One file pair for each of the 13 databases, compared with the old chain by complete dumps; tests that converted old rows are removed
- [x] 6.2 [unit] The migration images hold no `*.down.sql`
- [x] 6.3 READMEs, feature manifests and the commands that create the local databases again

## 7. Proof

- [x] 7.1 Release on kind, after the old release files are removed: roles, separate credential, SQL-only release, failing migration, restart of Postgres and the
  requested sync of `infra/gitops/README.md` that migrates again
  Evidence: 2026-12-25, every service logs in as `<svc>_app`; `identity_app`, the only login tested for it, is refused DDL, `schema_migrations`, `SET ROLE` and a table of `audit_db`; no pod of a service holds the migrator login; new SQL alone restarted no pod (after the image fix); a failed migration left the old pod running; Postgres kept its data, and with an empty claim the requested syncs migrated again.
- [x] 7.2 Full e2e on a fresh compose environment
  Evidence: 2026-12-26, fresh volumes: all 13 migrate jobs exit 0; 225 parallel, 5 overlay and 18 destructive scenarios pass; `reconcile` finds 0 differences; no `permission denied` in the log of Postgres. `dev` and `staging` were released on kind with the joined files.

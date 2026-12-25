## 1. The module

- [x] 1.1 [unit] Red tests in `tools/asdlc/tests/test_compat.py`
- [x] 1.2 `tools/devenv/compat.py`
- [x] 1.3 Trial on `652216659` and `dbf05960c`: only the whole set passes, see "Trial" below

## 2. Owner

- [ ] 2.1 Decide before the wiring whether a changed comment in a `.proto` file counts

## 3. Wiring of the comparison (later package, with A8)

- [ ] 3.1 [unit] `deploy()` calls `compat.refusals(root, units, services, moved, running)` before tests and builds, and stops with all refusals in one message
  - `moved`: context to commit for the contexts of the call; `running`: context to `commit` of the newest healthy release of the others
  - `services`: the names of the files in `infra/gitops/envs/<env>/services`
  - leave `platform` out of both, because it is no context of the map
- [ ] 3.2 [unit] Use it only for an environment that receives promotions. `pipeline.py auto dev` releases one context after another and would stop at the first changed contract
- [ ] 3.3 [unit] A rollback moves a context too: decide whether it stops or only prints the refusals
- [ ] 3.4 The group must have one commit. Contexts whose healthy releases in `dev` have different commits are refused when a contract between them differs
- [ ] 3.5 The checkout needs the commits of the running releases

## 4. Wiring of a failed migration (later package)

Read in the code, not run on a cluster. Today `problem()` returns the text of ArgoCD, `<sync status>: <message>`, cut at 200 characters. `report()` puts `<env>-<service>` before
it. No line names the database or the version. The log of the first pod holds the SQL error without the version; the pods after it say only `Dirty database version N`.
The time limit of `deploy.py` is 240 seconds and the one of the Job is 600, so the wait can also end while the Job still runs.

- [ ] 4.1 [unit] A function `migration_state(env, unit)` reads `version` and `dirty` of `public.schema_migrations` in `unit.db` of `units.yaml`:
  `kubectl -n agora-<env> exec deploy/postgres -- psql -U postgres -d <db> -Atc "SELECT version, dirty FROM schema_migrations"`. It only reads. An error is "not known", never "clean"
- [ ] 4.2 [unit] After `wait()` reports a service with a database as failed, and before `restore()` writes, read the state once. When it is dirty, the end of the run says
  `migration of <service> failed: database <db> is dirty at version <N>; the owner decides`
- [ ] 4.3 [unit] Before a release or rollback writes anything, read the state of each of its databases that exists. A dirty one stops the run with the same text. Without this the next run fails again
  after its tests and builds
- [ ] 4.4 [unit] Keep the restore of the release file: a release that stays `pending` is started again by each automatic run. The restore must keep the old migration image, which
  depends on the texts `OutOfSync` and `Unknown` today; use `dirty` for it
- [ ] 4.5 [unit] `NOT restored` must not hide the message of 4.2
- [ ] 4.6 No reset and no `repairTo`. Do not print the log of the Job, because it repeats the SQL of the file. The runbook says how the owner resets a database of `dev`
- [ ] 4.7 Proof on kind: a migration with wrong SQL stops, names database and version, and the old pods still answer

## Trial

Every context ran at the older commit, and one group at a time moved to the newer one.

| Commits | Changed packages | `audit`, `edge`, `growth`, `identity` with the services of `dev` | All 11 contexts with a service |
|---|---|---|---|
| `652216659` to `dbf05960c` (8 merges) | 9 of 19 | none may move alone; of 15 groups only all four together pass | none may move alone; only all together pass |
| 8 single merges before it, 5 of them | 0 | all four may move alone | all 11 may move alone |
| `f11da629f` to `652216659` | 1 | all four may move alone | 9 of 11 |
| `bf84969bc` to `823873e6a` | 4 | 2 of 4 | 1 of 11 |
| `e4892c187` to `bf84969bc` | 4 | none | 2 of 11 |

With comments left out of the comparison, `audit` could move alone in the first row and all four in the last one. The gateway calls 15 units and `audit` has 8 direct callers, so
a changed contract there pulls most contexts along. The check is useful when promotions follow merges closely, and close to "promote everything" when they do not.

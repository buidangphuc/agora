## 1. Promotion

- [x] 1.1 [unit] Red tests: copy of the healthy release, settings revision, refusals, restore of a group, switch
- [x] 1.2 `deploy.py`: `PROMOTED_FROM`, `promote`, one common end for release, promotion and rollback

## 2. Contracts

- [x] 2.1 [unit] Red tests: caller before provider, group in one commit, rollback, `dev` is not compared
- [x] 2.2 `deploy.py` calls `compat.refusals`

## 3. Failed migration

- [x] 3.1 [unit] Red tests: database and version are named, dirty stops before the tests, no answer is not clean, a running migration is waited for
- [x] 3.2 `deploy.py` reads version and dirty mark

## 4. Forms

- [x] 4.1 [unit] Red test, then the field `further` in `deploy.yaml` and `rollback.yaml`

## 5. Documents

- [x] 5.1 READMEs, runbooks, plan, feature manifest and floor

## 6. Findings of the review

- [x] 6.1 [unit] Red tests, then code: failed rollback in `dev`, group that was cut off, context that was never healthy, calls at the promoted commit, next step of a missing setting
- [x] 6.2 [unit] Tests for a dirty database of an environment that was off (promotion, rollback) and for no answer after a failed release
- [x] 6.3 [unit] Red test, then `gitea.write` starts no background maintenance of Git: it could still write into the scratch copy while that was deleted, and ended the run after its push

## 7. Proof on kind

- [x] 7.1 `growth` moves alone from `dev` to `staging` with the same tags; no other pod of `staging` restarts
  Evidence: 2026-12-25, 29 s, tags and `configRevision` of `dev`, only the pods of `promotion` and `referral` are new.
- [x] 7.2 `edge` before `growth` with a changed contract of `referral` is refused and names `growth`; both together are one commit
  Evidence: 2026-12-25, each of the two alone was refused with the name of the other and without a commit; both together were one commit, healthy in 32 s.
- [x] 7.3 A migration with wrong SQL stops, names database and version, the old pods still answer, and the restore gets healthy without starting the old migration Job
  Evidence: 2026-12-25, `database audit_db is dirty at version 4 ... audit restored`; the old pod was ready and answered all the time, and no migration Job started after the restore.
- [x] 7.4 The next deploy of that context is refused before its tests; after the reset of the runbook and a fix it is healthy
  Evidence: 2026-12-25, refused in 2 s; the three commands of the runbook worked as written, and the fix was healthy at version 4.
- [x] 7.5 A migration of more than 240 seconds is not cut off
  Evidence: 2026-12-25, a migration with `pg_sleep(330)` ran in one Job, `still runs, waiting longer`, healthy after 430 s with the tests.
- [x] 7.6 The form `deploy` with `edge` and `growth` in the text field promotes both; a wrong name is refused
  Evidence: 2026-12-26, in Gitea on `main` at 24d3552d2: `edge` with `growth` in `further` promoted both in 80 s with the image tags of `dev`; `grwoth` was refused in 10 s, the run is red and names the known contexts, and `staging` did not change.
- [x] 7.7 A rollback in `staging` leaves `dev` as it is
  Evidence: 2026-12-25, `growth` back in 26 s with the newest migration image kept; Applications and pods of `dev` identical.
- [x] 7.8 A failed group with a context that is new in `staging`: the others come back, and ArgoCD deletes the Applications and pods of the new one
  Evidence: 2026-12-25, `audit` and `growth` restored in one commit; Application, pod and Service of the gateway deleted. It took 1025 s, because refused tries counted as running; with the fix a refused migration of one context took 250 s on 2026-12-26.
- [x] 7.9 With a dirty `audit_db` in `staging`: `--running off` warns and switches off; `--running on` names database, version and service soon after Postgres answers, and the other services get healthy. After the runbook the service comes back
  Evidence: 2026-12-26, a trial migration that `staging` refuses: failed and `audit restored` after 250 s; off warned and took 17 s; on named database, version and service after 4 s, the other services got Healthy and the gateway answered 200; after the mark was set back `audit` ran again in about 40 s and the next promotion was Healthy.

## 8. Switch with a dirty database

- [x] 8.1 [unit] Red tests: warning at off, error at on, running migration, no answer of Postgres
- [x] 8.2 `deploy.py`: one function reads the databases for a release and for the switch
- [x] 8.3 Runbook, `infra/cluster/README.md`, plan, feature manifest and floor
- [x] 8.4 [unit] Red tests, then code: a migration that ends during the look, and a database that gets dirty after it

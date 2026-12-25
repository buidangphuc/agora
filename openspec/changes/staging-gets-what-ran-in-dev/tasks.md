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

- [ ] 7.1 `growth` moves alone from `dev` to `staging` with the same tags; no other pod of `staging` restarts
- [ ] 7.2 `edge` before `growth` with a changed contract of `referral` is refused and names `growth`; both together are one commit
- [ ] 7.3 A migration with wrong SQL stops, names database and version, the old pods still answer, and the restore gets healthy without starting the old migration Job
- [ ] 7.4 The next deploy of that context is refused before its tests; after the reset of the runbook and a fix it is healthy
- [ ] 7.5 A migration of more than 240 seconds is not cut off
- [ ] 7.6 The form `deploy` with `edge` and `growth` in the text field promotes both; a wrong name is refused
- [ ] 7.7 A rollback in `staging` leaves `dev` as it is
- [ ] 7.8 A failed group with a context that is new in `staging`: the others come back, and ArgoCD deletes the Applications and pods of the new one

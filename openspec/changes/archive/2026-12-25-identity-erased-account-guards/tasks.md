## 1. Identity

- [x] 1.1 Red tests: a login and a redeem that overlap the erasure, `SetUserStatus` on an erased account, `ListUsers` with an erased account
- [x] 1.2 `CreateSessionForPassword` and `SetStatus` refuse an erased account under the row lock; the service maps the refusals
- [x] 1.3 `USER_STATUS_DELETED` in the admin mapping
- [x] 1.4 Red tests: a restriction during a login, a password replaced or an account erased during `ChangePassword`, an erasure and a restriction during a redeem, every other write that waits for the erasure
- [x] 1.5 Token status from the locked row, hash compared under the lock, user row locked first by every write

## 2. Verification

- [x] 2.1 Red tests: concurrent submissions of one user, a submission that finishes last, an upload after the erasure
- [x] 2.2 One submit lock per user, creation time taken under the lock
- [x] 2.3 `UserErased` keeps the grants without an owner for the abandoned-grant sweep

## 3. Specs and docs

- [x] 3.1 Deltas, `FEATURES.yaml` and `README.md` of `identity` and `verification`
- [x] 3.2 `openspec validate --strict` and `spec_sync.py --strict`

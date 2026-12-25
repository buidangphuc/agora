## 1. From code to release

- [x] 1.1 [unit] Red tests: selection, refusal of uncommitted code, failing tests, retry
- [x] 1.2 Selection, tests and build in `deploy.py`

## 2. Back to a healthy release

- [x] 2.1 [unit] Red tests: restore, first release, migration image, rollback
- [x] 2.2 `status`, restore and `--rollback`; `migrate.tag` in the chart

## 3. Proof on kind

- [x] 3.1 The five services are tested, built and released from a commit
- [x] 3.2 A change in `promotion` tests, builds and restarts only `promotion`
- [x] 3.3 A version that starts but never gets ready is replaced by the healthy one
- [x] 3.4 A rollback across a real migration works, and so does the next release

## 4. Documents

- [x] 4.1 README, plan, feature manifest and floor

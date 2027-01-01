Needs `return-lines-contract`; task 2.1 also lane O of `returns-name-their-lines`. One lane, N. Files: `contexts/messaging/**`.

## 1. Notices

- [x] 1.1 Red: kind, units and the value 0 in `undo_notices_test.go`; 120 and 121 out of the skipped names in `audience_test.go` (unit)
- [x] 1.2 `undo_notices.go` as in the design
- [x] 1.3 Red then green: one notice 121 for a return of value 0 from request to decision, each event twice (Postgres, `undo_notices_pg_test.go`)

## 2. Proof and docs

- [ ] 2.1 After the merge of lane O: `order_golden_test.go` reads the lines of the decided returns and the two files `return_changed_*.golden.json`
- [ ] 2.2 One entry per scenario in `contexts/messaging/notification/FEATURES.yaml`; README, table of the notices
- [ ] 2.3 `make check UNIT=notification`; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

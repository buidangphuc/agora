Needs `undo-feedback-contract` and lane N of logistics step L3 in `main`. Runs beside `order-tells-the-stage`, `payment-plain-answers` and the app lanes.

## 1. Audience

- [ ] 1.1 Write the spec blocks of the table in the design again on the text that L3 left in `main`
- [ ] 1.2 Red: `store/audience_pg_test.go`, `rpc/audience_test.go`, `events/audience_test.go` over all handlers (integration)
- [ ] 1.3 Migration `0004_notice_audience` up and down; the column in store, inbox and RPCs; the audience of listing, chat, referral and parcel notices

## 2. Money

- [ ] 2.1 Red: `events/undo_notices_test.go`: every value of `ReturnStatus`, `UndoStage`, `CancelReason`, `UndoKind` and both flags against the table (unit)
- [ ] 2.2 Red: `events/undo_notices_pg_test.go`: once, together, late money and delay once, erased reader with the hash and after its purge, preferences (integration)
- [ ] 2.3 `events/undo_notices.go`; the three events in `NewOrderHandler`; the marks of late money and of the delay; the guard for an erased reader and the marks of the event
- [ ] 2.4 Red then green: MONEY in `prefs` and in the gate of `events.go`

## 3. Codes for the rest

- [ ] 3.1 Red then green: codes 1, 2, 3 and 7 (`order_test.go`, `order_build_test.go`); the sentences, `vntime.go` and their text tests go
- [ ] 3.2 A source test refuses a Vietnamese letter in the Go code of `N/events` outside tests

## 4. Docs and proof

- [ ] 4.1 README of `notification` (events, codes, audience, preferences); `docs/architecture/DATA_ARCHITECTURE.md`
- [ ] 4.2 `FEATURES.yaml`: one entry per scenario; the entries of the removed scenarios go, with `Counts-Fall:` in the commit
- [ ] 4.3 `make check UNIT=contexts/messaging/notification`; `go test ./contracts/...`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

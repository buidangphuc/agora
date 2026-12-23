## 1. E2e track

- [x] 1.1 `chat/chat_room_access.feature`: two buyers and one seller

## 2. Code track (gateway)

- [x] 2.1 Red tests: room access, one call as the caller, equal refusals, chat down, no call per event
- [x] 2.2 Ask chat before the room is opened
- [x] 2.3 Red tests: stalled stream, steady stream, slow reader
- [x] 2.4 Idle limit in `StreamChat`
- [x] 2.5 Red test: every served service has a cockpit row
- [x] 2.6 Cockpit rows
- [x] 2.7 Red test, then a failed room check logs the upstream code
- [x] 2.8 README and FEATURES.yaml

## 3. Verification

- [x] 3.1 `go vet` and `go test` green in `edge/gateway`
- [x] 3.2 `openspec validate chat-room-access --strict` and `spec_sync.py chat-room-access --strict`
- [x] 3.3 e2e scenario green against a stack

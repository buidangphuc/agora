## 1. E2e track

- [ ] 1.1 `chat/chat_live_push.feature`: the seller's message shows in the open conversation of the buyer (e2e); written, green against a stack
- [ ] 1.2 FEATURES.yaml of `chat` and `gateway` for every scenario

## 2. Code track (gateway)

- [ ] 2.1 Red tests: hint payload, two replicas, start at the end, bad record, other types, no group, gauges, room over HTTP, broker outage, setting
- [ ] 2.2 `internal/chatfeed`, `CHAT_EVENTS_TOPIC`, lifecycle component in `app.Run`
- [ ] 2.3 README, CONTEXT_MAP.md, units.yaml, comments in `realtime.go` and `redpanda.yaml`

## 3. Code track (buyer)

- [ ] 3.1 Red tests: stream, joined hints, poll interval, reconnect, hidden tab, unsent message, thread switch
- [ ] 3.2 Live thread hook and merge that keeps unsent messages
- [ ] 3.3 README

## 4. Verification

- [ ] 4.1 Go tests of `gateway` and the chat tests, `tsc` and lint of `buyer`
- [ ] 4.2 Gate jobs `specs features repo tdd`
- [ ] 4.3 e2e run: new scenario, and by hand two gateway replicas with one browser on each

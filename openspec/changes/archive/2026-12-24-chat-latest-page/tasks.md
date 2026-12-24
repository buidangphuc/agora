## 1. E2e track

- [x] 1.1 `chat/chat_latest_page.feature`: a conversation of 60 messages, written; green against a stack

## 2. Code track (chat)

- [x] 2.1 Red tests: 60 messages on Postgres, equal timestamps, pages counted from the newest message
- [x] 2.2 `GetThreadMessages` pages back from the newest message
- [x] 2.3 README and FEATURES.yaml

## 3. Code track (buyer)

- [x] 3.1 Red tests: cursor in the gateway module, older page, merge on refresh, failed load, thread switch, scroll position
- [x] 3.2 Older-messages button and merge by message id
- [x] 3.3 FEATURES.yaml

## 4. Verification

- [x] 4.1 `go vet` and `go test` green in `chat` and `gateway`
- [x] 4.2 `npm run check` and `npm run build` green in `buyer`
- [x] 4.3 `openspec validate chat-latest-page --strict` and `spec_sync.py chat-latest-page --strict`

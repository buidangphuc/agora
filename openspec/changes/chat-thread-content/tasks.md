## 1. E2e track

- [x] 1.1 `chat/chat_thread_listing.feature`: a new thread shows the product's title and picture

## 2. Code track (chat)

- [x] 2.1 Red tests: title and image of a new thread, malformed rich messages, built-in quick replies, second migration
- [x] 2.2 `ReadListing` returns seller, title and first image key
- [x] 2.3 Rich message checks and their error rules
- [x] 2.4 Built-in quick replies and migration 0002
- [x] 2.5 README and FEATURES.yaml
- [x] 2.6 Red test, then `UserErased` clears the product of the seller's threads

## 3. Code track (buyer)

- [x] 3.1 Red tests: picture, icon without a picture, card without its payload
- [x] 3.2 Picture URL in the gateway module, picture in list and header, card without its payload
- [x] 3.3 FEATURES.yaml

## 4. Verification

- [x] 4.1 `go vet` and `go test` green in `chat`
- [x] 4.2 `npm run check` and `npm run build` green in `buyer`
- [x] 4.3 `openspec validate chat-thread-content --strict` and `spec_sync.py chat-thread-content --strict`
- [ ] 4.4 e2e scenario green against a stack

## 1. Notification

- [x] 1.1 Red: each typed reason gives its Vietnamese label; `SELLER_ENFORCEMENT` sends nothing
- [x] 1.2 `listing_decision.go` reads the enum
- [x] 1.3 Red: erasure of a sender, late chat event, race, purge, old rows
- [x] 1.4 Migration 0002, `actor_id`, hash, neutral text, purge after 14 days

## 2. Promotion

- [x] 2.1 Red: status store, order of events, consumer from the start of the topic, erasure
- [x] 2.2 Migration 0002, consumer group `promotion.account-status`, dead-letter topic in compose and in the cluster
- [x] 2.3 Red: renewal of a banned and a suspended seller, a ban between the two halves
- [x] 2.4 Renewal sweep and ad query

## 3. Buyer app

- [x] 3.1 The product page says 15 days

## 4. Common

- [x] 4.1 READMEs, `FEATURES.yaml`, `DATA_ARCHITECTURE.md`
- [ ] 4.2 e2e on staging: `listing_moderation.feature`, `seller_plans.feature`, `buyer_sponsored_slots.feature`

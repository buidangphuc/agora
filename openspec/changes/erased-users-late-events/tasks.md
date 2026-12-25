## 1. Setting

- [x] 1.1 Red tests: local default, empty value, strict environment, compose value
- [x] 1.2 `ERASURE_TOMBSTONE_SECRET` in `promotion`, `referral`, `recsys`, compose and the README tables
- [ ] 1.3 The line in the three `.env.example` files (by the owner: agents do not write environment files)

## 2. Promotion

- [x] 2.1 Red tests: late registration and verdict, race in both orders, verdict sweep, keyed hash, failed erasure, log
- [x] 2.2 Migration `0002_erased_users`, lock and look-up in the consumers, order of the erasure

## 3. Referral

- [x] 3.1 Red tests: late registration and order, race in both orders, keyed hash, failed erasure, log
- [x] 3.2 Migration `0002_erased_users`, lock and look-up in the consumers

## 4. Recsys

- [x] 4.1 Red tests: late event, other users in the batch, race on a real Redis, keyed hash without expiry
- [x] 4.2 Redis set `recs:erased_users`, look-up under the watch of the nearline write

## 5. Specs and docs

- [x] 5.1 Deltas, `FEATURES.yaml` and `README.md` of the three units

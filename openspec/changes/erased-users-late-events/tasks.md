## 1. Setting

- [x] 1.1 Red tests: local default, empty value, strict environment, compose value
- [x] 1.2 `ERASURE_TOMBSTONE_SECRET` in `promotion`, `referral`, `recsys`, compose and the README tables
- [x] 1.3 The line in the three `.env.example` files (by the owner: agents do not write environment files)

## 2. Promotion

- [x] 2.1 Red tests: late registration and verdict, race in both orders, verdict sweep, keyed hash, failed erasure, log
- [x] 2.2 Migration `0002_erased_users`, lock and look-up in the consumers, order of the erasure

## 3. Referral

- [x] 3.1 Red tests: late registration and order, race in both orders, keyed hash, failed erasure, log
- [x] 3.2 Migration `0002_erased_users`, lock and look-up in the consumers

## 4. Recsys

- [x] 4.1 Red tests: late event, other users in the batch, race on a real Redis, keyed hash without expiry
- [x] 4.2 Redis set `recs:erased_users`, look-up under the watch of the nearline write

## 5. Calls, publish and session state

- [x] 5.1 Red tests: calls of an erased user over gRPC and during the erasure in `referral` and `promotion`, renewal sweep
- [x] 5.2 Lock and look-up in the writes of both services, `NOT_FOUND`
- [x] 5.3 Red tests: erasure at four points of a publish on real stores, session state without a session id
- [x] 5.4 Look-up before the writes and before the switch of a publish, session key in the erasure

## 6. Specs and docs

- [x] 6.1 Deltas, `FEATURES.yaml` and `README.md` of the three units

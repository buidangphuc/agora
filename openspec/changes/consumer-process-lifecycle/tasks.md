## 1. SDK

- [x] 1.1 Red, then green: readiness is NOT_SERVING until the first probe has passed
- [x] 1.2 Red, then green: `kafkax.Closer` against joining consumers, a hanging broker and a poll that blocks rebalances
- [x] 1.3 `testkit`: a broker that stops and starts again, and `WaitServing`

## 2. Services

- [x] 2.1 Every service closes its consumer clients with `kafkax.Closer`; the copies in referral and gateway are removed
- [x] 2.2 Red, then green: referral keeps the whole grace for running calls
- [x] 2.3 Red, then green: the relay, the indexer and a consumer without query RPCs follow Kafka
- [x] 2.4 `GRPC_PORT` and gRPC probes for the indexer in compose and GitOps
- [x] 2.5 payment and verification outlive a broker outage

## 3. Docs

- [x] 3.1 README and CHANGELOG of `packages/go`, README of analytics and search
- [x] 3.2 FEATURES entries

## 4. Verification

- [x] 4.1 `openspec validate consumer-process-lifecycle --strict`, `spec_sync.py consumer-process-lifecycle --strict`
- [x] 4.2 `ci_local.sh specs features repo`
- [x] 4.3 Full Go suite of every touched unit

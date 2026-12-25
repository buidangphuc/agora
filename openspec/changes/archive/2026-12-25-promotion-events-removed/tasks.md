## 1. Tests first

- [x] 1.1 Red tests: creates without the outbox table, a write during a Kafka outage; tests of the outbox go

## 2. Implementation

- [x] 2.1 `promotion`: remove the event code, the relayer, the purge and the settings; migration `0005`
- [x] 2.2 Contract: remove both messages, with an exception in `contracts/buf.yaml`
- [x] 2.3 Topic lists of compose and GitOps
- [x] 2.4 README of `promotion` and `notification`, `AGENTS.md`, architecture documents, `FEATURES.yaml`

## 3. Verification

- [x] 3.1 Go tests of `promotion` and of the contract, the topic agreement tests

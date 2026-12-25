## Why

The plain local stack runs a model server that `search` never calls, so search by meaning works only with the e2e overlay. `EMBEDDING_DIM` is documented
but no code reads it, and some READMEs and comments describe a state that is gone.

## What Changes

- Compose gives `search` and `search-indexer` the address of `modelserve`; the e2e overlay drops its copy.
- `EMBEDDING_DIM` goes from `search`.
- The `.env.example` files of the web apps match the settings the apps read, and `admin` gets one.
- `contracts/buf.yaml` drops the exception for `identity.proto`, whose deletion is on main.
- The ACL comment of the broker names the only producer and the consumer groups of the other topics.
- READMEs: accepted limits get one line each, and per-unit sentences about a missing CI go.

## Capabilities

### Modified Capabilities
- `local-compose-infra`

## Impact

`infra/compose/services.yaml`, `e2e/compose/standing.yaml`, `contexts/catalog/search`, `.env.example` files, comments and READMEs. No contract, event or
database change.

## Non-goals

- The names of the referral dead-letter topics and the README of `referral` (another change works there).
- No broker with authentication; the ACLs stay a comment.

## Non-functional requirements

- `search` waits a few seconds longer at start, for `tei-fake` and `modelserve`. Embedding calls on the plain stack go to the fake.

## Data classification

No new data is collected, stored or sent.

## Threat model

- No new caller and no new input: `search` already calls `modelserve` in the e2e stack and in the cluster.

## Why

The contract lives in `platform-core/packages/proto`, but 20 units commit their own copy of it: 222 files, 21 of them
older than the source. Every contract change repeats the same edit in up to 19 units, and the copy checks only cover the
files somebody listed. All units are in one repository, so the reason for the copies in ADR-0001 (separate clones) is gone.

## What Changes

- Every consumer generates from `platform-core/packages/proto`. Its `buf.gen.yaml` lists the packages it needs.
- All `.proto` files, `buf.yaml` and `buf.gen.yaml` files under `team-*/proto` are deleted, with `platform-core/tools/sync-proto.sh`,
  the ten `*consumer_copies_test.sh` scripts and the copy tests in Go.
- The checks on the contract itself stay: lint, breaking changes, renumbering (`wire_gates_test.sh`) and regeneration
  (`consumer_codegen_test.sh`).
- `team-ai` generates its stubs from the source, and its image gets the source as a named build context.
- `scripts/repo_doctor.py` fails on a second `.proto` file and on a codegen input that is not the source.
- ADR-0021 supersedes ADR-0001.

## Capabilities

### New Capabilities
- `proto-single-source`: one source for the contract, and generated code per consumer.

### Modified Capabilities
- `audit-query-contract`, `checkout-contract`, `discovery-followups-contract`, `discovery-seo-contract`, `docs-ai-data-contract`,
  `engagement-review-contract`, `flash-stock-contract`, `hardening-contract`, `identity-handoff-contract`, `loop-events-contract`,
  `monetization-contract`, `order-admin-audit`, `order-lifecycle-contract`, `promotion-admin-contract`,
  `q7-referral-welcome-contract`, `seller-centre-contract`, `trust-contract`, `trust-legal-contract`: the requirement to hold an
  identical copy goes. Scenarios about the contract itself stay, with the new script names.

## Impact

- All `team-*` units, `platform-core`, `platform-e2e` support files that read a proto, `scripts/`, CI path filters, `docker-compose.services.yaml`.
- No message, field, RPC, database, topic or deploy name changes. Units with an old copy now compile against the current contract.

## Non-goals

One shared generated package, pinned contract versions, and any change of the contract.

## Non-functional requirements

Generated code stays gitignored and per unit, so image build contexts stay as they are, except `team-ai`. A unit generates only
the packages it uses. The old and the new code read the same wire format, so services can be deployed in any order.

## Data classification

No data is collected, stored, logged or sent.

## Threat model

none - no new trust boundary. The build of `team-ai` reads one more directory of the same repository.

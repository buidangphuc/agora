## Why

Nothing names the boundary between groups of services, and nothing stops a new synchronous call from growing the call
cycle between Identity, Catalog, Ordering, Payment and Promotion. `CODEOWNERS` names placeholder teams and is the only
place that maps specs to services.

## What Changes

- `platform-core/docs/contexts.yaml` lists ten bounded contexts, the units outside them, the allowed synchronous calls and
  the unit that owns a spec. `CONTEXT_MAP.md` explains it and ADR-0020 records the decision.
- `scripts/repo_doctor.py` fails on a unit without a context and on an undeclared call, and warns about a declared call
  that nobody uses.
- The rule for a new service in `AGENTS.md` section 6 changes from "a new table means a new repo" to "split only for a
  named reason that outweighs the reasons to keep together".
- `CODEOWNERS` names the real owner.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `repo-coherence`: two added requirements, for the context map and for declared calls.

## Impact

- `platform-core/docs/`, `scripts/repo_doctor.py` and its tests, `AGENTS.md`, `CODEOWNERS`, `README.md`,
  `docs/ONBOARDING.md`, `docs/asdlc/`. No runtime change.
- `repo_doctor.py` now needs PyYAML, which the CI job already installs.

## Non-goals

Moving directories, merging services, reducing the call cycle, and checking GitOps manifests.

## Non-functional requirements

`repo_doctor` still needs no Docker, Go or buf.

## Data classification

No data is collected, stored, logged or sent.

## Threat model

none - no new trust boundary.

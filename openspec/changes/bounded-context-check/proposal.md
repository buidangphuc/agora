## Why

Nothing names the boundary between groups of services, and nothing stops a new synchronous call from growing the call
cycle between Identity, Catalog, Ordering, Payment and Promotion. `CODEOWNERS` names placeholder teams and is the only
place that maps specs to services.

## What Changes

- `units.yaml` at the repository root lists ten bounded contexts, the units outside them, where each unit lives and how it
  is deployed, the allowed synchronous calls and the unit that owns a spec. Every tool reads it through `scripts/units.py`. `CONTEXT_MAP.md` explains it and ADR-0020 records the decision.
- `scripts/repo_doctor.py` fails on a unit without a context or a directory, on a map that disagrees with the deployment and on an undeclared call, and warns about a declared call
  that nobody uses.
- `scripts/units.py --check` fails when a count of units, manifests, features, compose services or codegen files is under
  the committed floor `scripts/asdlc/floor.yaml`.
- The rule for a new service in `AGENTS.md` section 6 changes from "a new table means a new repo" to "split only for a
  named reason that outweighs the reasons to keep together".
- `CODEOWNERS` names the real owner.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `repo-coherence`: three added requirements, for the context map, for declared calls and for the floor of counts.

## Impact

- `units.yaml`, `scripts/units.py`, `platform-core/docs/`, `scripts/repo_doctor.py` and its tests, `AGENTS.md`, `CODEOWNERS`, `README.md`,
  `docs/ONBOARDING.md`, `docs/asdlc/`. No runtime change.
- `repo_doctor.py` now needs PyYAML, which the CI job already installs.

## Non-goals

Moving directories, merging services, reducing the call cycle, and checking calls in GitOps manifests.

## Non-functional requirements

`repo_doctor` still needs no Docker, Go or buf.

## Data classification

No data is collected, stored, logged or sent.

## Threat model

none - no new trust boundary.

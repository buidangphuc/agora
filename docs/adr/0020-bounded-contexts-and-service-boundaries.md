# ADR-0020 — Bounded contexts and the rule for creating or merging a service

**Status:** Accepted; amended by ADR-0023 (directories by context) and ADR-0026 (a split by responsibility) · **Date:** 2026-12-22 · **Relates to:** ADR-0001, ADR-0002, ADR-0005, ADR-0007

## Context

The old rule, "a new table plus its own lifecycle means a new repo", produced one service per noun and gave no name to
the boundary between groups of services. Measured on the current code:

- All 27 synchronous calls between services that serve users cross the ten contexts of `CONTEXT_MAP.md`; no merge inside
  a context removes one.
- Identity, Catalog, Ordering, Payment and Promotion call each other in a cycle, and nothing stopped a new call from
  growing it.
- Everything lives in one git repository, so a separate directory gives a service no independence of its own.
- `CODEOWNERS` named placeholder teams that do not exist, and was the only place that mapped specs to services.

## Decision

1. **Ten bounded contexts**, described in `docs/architecture/CONTEXT_MAP.md` and listed in
   `units.yaml` at the repository root. Every unit has exactly one place there: a
   context with a subdomain kind (core, supporting or generic), or a group outside the contexts.
2. **Synchronous calls are declared.** `units.yaml` lists each allowed caller, callee and address setting. A new call
   is a reviewed change to that file. Prefer an event when the caller does not need the answer in the same request.
3. **`tools/asdlc/repo_doctor.py` enforces both** in the `repo` CI job.
4. **Rule for a new service.** Add a package to a service of the same context by default. Split only for a named reason
   that outweighs the reasons to keep the code together.

   | Reasons to split | Reasons to keep together |
   |---|---|
   | Unrelated scope | One database transaction |
   | Different rate of change | One workflow |
   | Different scaling need | Shared domain code |
   | Fault isolation | Shared data |
   | Different security need | |
   | Expected growth in an independent direction | |

   A new table is not a reason. Load alone is not either: run more instances.
5. **Rule for a merge.** The same lists, read the other way: merge two units of one context when no reason to split still
   holds and the merge removes a call, a transaction problem or a unit nobody needs apart. Never merge across contexts.
6. **Record it.** A split or a merge needs an ADR that names the winning reasons and the ones that lost, plus the change to
   `units.yaml`.
7. **The spec to unit mapping** moves from `CODEOWNERS` to `specs` in `units.yaml`. `CODEOWNERS` names the real owner.

No service is merged or moved by this decision. `team-sharing` into `team-referral` is the only merge candidate, and it
would save two containers (done in ADR-0022). `team-audit` stays separate: many services write to it, and its write is audit first, fail closed.

## Alternatives considered

- **Group the directories by context.** Rejected for now: it changes navigation, not coupling, and touches 86 to 2,734
  path references per context.
- **Keep the old rule.** Rejected: it splits by table and never asks what the split costs.
- **Check call sites instead of addresses.** Rejected: it needs a parser per language, while every call between units today takes its address from a setting.

## Consequences

- A new cross-context call, or a unit with no context, fails CI until the map says otherwise.
- The check reads the root compose file and `team-ai` settings. GitOps manifests are not covered.
- `repo_doctor.py` needs PyYAML and reports an error without it.
- The call cycle stays. The contexts in it share one availability until a separate design reduces it.

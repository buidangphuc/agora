---
name: repo-doctor
description: Detect when the layers of this repository have drifted out of sync — a service directory missing from docker-compose or the AGENTS.md port table, a port collision, a unit or a synchronous call missing from units.yaml, a proto contract changed in `contracts` but not regenerated in consumers, generated code hand-edited, or an OpenSpec change whose scenarios lack e2e coverage. Use before opening a PR, before archiving an OpenSpec change, after adding/removing a service, or whenever asked "is everything in sync / consistent / có bị lệch không". Composes the existing gates (spec-check, buf breaking, make check) with static cross-repo checks and the boundary reviewers into one drift report.
---

# repo-doctor — keep the layers from drifting

This repository has many layers that must agree: **service dirs ↔ docker-compose ↔
AGENTS.md port table ↔ `units.yaml` ↔ gitops**, **proto contract ↔ generated code ↔ each
consumer**, **OpenSpec scenarios ↔ FEATURES.yaml ↔ e2e**, **plan write-sets ↔
LOCK.md**. Each has its own tool; nothing checks them *together*. This skill runs
one coherence sweep and reports every drift with a fix pointer. It does not fix —
it reports; you (or the right skill) fix.

## When to run
- Before opening a PR that touched more than one repo.
- Before `openspec archive <id>` (drift is cheapest to catch pre-archive).
- Right after `new-go-service` (registration is the #1 drift).
- After any `proto-change` (propagation to consumers is the #2 drift).
- Any time the user asks whether things are consistent / "có bị lệch không".

## Run order → what each layer catches

1. **Static structural drift (always; no toolchain needed).**
   ```bash
   e2e/.venv/bin/python tools/asdlc/units.py --check          # map against the tree, counts against tools/asdlc/floor.yaml
   e2e/.venv/bin/python tools/asdlc/repo_doctor.py --root .   # or any python3 with PyYAML
   e2e/.venv/bin/python tools/devenv/pipeline.py check        # ci.yaml of every context, no code of another context
   e2e/.venv/bin/python -m pytest -q infra/gitops/tests/test_environments.py   # both environments run every service, with all settings
   ```
   Catches: a unit absent from compose (won't run) or from the AGENTS.md §2
   port table (doc drift), a port, database, image or cluster kind that differs from `units.yaml` (❌), port collisions, no
   `packages/go/gen` (codegen not run), missing `FEATURES.yaml`.
   Against ADR-0021: a `.proto` file outside `contracts`, or a `buf.gen*.yaml` that reads another input (❌).
   Against `units.yaml` (ADR-0020): a unit without a context or a directory, a directory or
   `FEATURES.yaml` outside the map, an address of another unit in compose or in `ai`
   settings with no declared call, a map entry that names an unknown unit or spec (❌), a declared call nobody uses (⚠️).
   → ❌ = runtime-breaking, block. ⚠️ = doc/wiring drift, fix or justify.

2. **Contract propagation drift (when proto changed).** A `proto-change` must reach
   every consumer. Find who consumes the changed package and confirm each regenerated:
   ```bash
   pkg=platform/<domain>/v1
   git grep -l "gen/$pkg" -- '*.go'; git grep -l "$pkg" -- '*buf.gen.yaml'; grep -n -A10 "^PACKAGES" "$(tools/asdlc/unit_path.sh ai)/scripts/gen_proto.py"
   ```
   For each consumer, its generated code (`packages/go/gen` for all Go units) must be newer than the contract change and
   must NOT be hand-edited. The `guard-generated` hook blocks hand-edits live. Generated code is
   gitignored, so `git diff` shows neither a hand-edit nor a stale stub: regenerate to be sure.
   Behind consumers → run the `proto-change` skill's regeneration step.
   → drift = a consumer still on the old contract.

3. **Spec↔e2e drift (when an OpenSpec change is in flight).** Delegate to the owned gate:
   ```bash
   make -C e2e features-check           # also: every scenario has an owner entry, every app entry a backend
   make -C e2e spec-check CHANGE=<id>   # every #### Scenario has an e2e or a named lower test
   ```
   → red = a scenario without evidence at any level (violates AGENTS.md §9b).

4. **Boundary + auth drift (when service/gateway/proto/auth changed).** Run the
   reviewers over the diff as the semantic gate:
   - `contract-boundary-reviewer` — frontend→gateway only, DB-per-service, right
     broker, no forked contract.
   - `auth-scope-reviewer` — every new/changed RPC has a `RequireScopes` gate; no
     verifier outside the gateway; principal not spoofable.
   → any BLOCKING finding = a boundary drifted from AGENTS.md §3/§4.

5. **Plan drift (when a `plans/<id>/` exists).**
   ```bash
   e2e/.venv/bin/python tools/asdlc/validate_plan.py plans/<id>
   ```
   → write-set overlap, unlocked spec, or `[UNRESOLVED]` left behind.

## Output — one report
Summarize as a table: **Layer | Status (✅/⚠️/❌) | Drift | Fix**. Lead with any ❌
(runtime-breaking / block the PR), then ⚠️ (doc/coverage drift), then ✅. For each
drift name the exact file and the skill/command that fixes it — don't fix silently.
End with a one-line verdict: **safe to merge/archive** or **N blockers**.

## Scope discipline
Report only. Skip a layer that doesn't apply (no proto change → skip step 2) and say
so, rather than running everything blindly. Steps 3–4 need Docker/venv and a change
id — if unavailable, print the command for the user instead of failing the sweep.

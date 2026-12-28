---
name: initiative-build
description: Build a locked ASDLC v2 initiative (plan section 13, steps 4-5) — verify plans/<id>/LOCK.md is approved and unchanged, build slices in DAG order (contract slices first and sequential, then waves of slices whose write-sets are disjoint per validate_plan.py), each slice through feature-run, then converge with features-check, the full e2e suite and feature-reviewer per change, and stop for the human before any merge or archive. Use after initiative-plan once the human has signed LOCK.md.
allowed-tools: Agent, Bash, Read, Edit, Write, Glob, Grep
license: MIT
metadata:
  author: asdlc-v2
  version: "1.0"
---

# initiative-build — slices in DAG order, then converge

The MAIN session orchestrates and runs `feature-run` for every slice (subagents cannot spawn
subagents). It writes only `plans/<id>/**` and `metrics/runs/**`; code/tests come from the
feature-run workers. `ROOT` = main tree, `WT=$ROOT-<id>` (integration worktree, a sibling of the main tree), `PY=$ROOT/e2e/.venv/bin/python`.

## Inputs
- `id` — initiative with `plans/<id>/{00-spec.md, slices.yaml, LOCK.md}`.

## Preconditions (refuse to start otherwise)
1. `LOCK.md` has `status: approved` and a non-empty `approved-by:`; every slice row is ticked `[x]`
   (unticked slices are skipped and reported).
2. Each slice's current digest equals the LOCK.md digest (command in initiative-plan). A changed
   spec → STOP: the human re-locks via initiative-plan.
3. `$PY tools/asdlc/cross_change_check.py --slices plans/<id>/slices.yaml` exits 0.

## State and metrics
`plans/<id>/run/initiative-build.md` — wave table (wave, slices, base branch, status), plus a
pointer to each slice's `plans/<id>/run/<slice>.md` (written by feature-run). Resume from it.
Events go to `metrics/runs/<id>.build.jsonl`; per-slice metrics stay in `metrics/runs/<slice>.jsonl`.

## Steps
Run every test/coverage/gate command below through the `gate-digest` skill (`tools/asdlc/gate_digest.py`): decide from its JSON verdict; open logs only at a named failure.
1. **Waves from the DAG.** Start from the LOCK.md build order.
   - Wave 0: slices owned by `contracts`, one at a time, in order.
   - Next waves: DAG levels. For each slice write a packet
     `plans/<id>/wave<N>-task<M>-<slice>.md` with `## Write-set` (union of the write-sets in its
     `tasks.md`, e2e files included) and `## Verify` (its test + e2e commands), then:
     ```bash
     $PY tools/asdlc/validate_plan.py plans/<id>
     ```
     A same-wave overlap error (the hot files noted in 00-spec) → move the later slice to the
     next wave and re-run until clean. Write the final wave table to the state file.
2. **Branches.** One local integration branch in its own worktree:
   `git worktree add $WT -b asdlc/<id> main`. Each slice's feature-run
   worktree branches from `asdlc/<id>` as it stands when the slice's wave starts, so it sees all
   its dependencies. Never touch the user's branch.
3. **Build each wave.** Run `feature-run` for every slice of the wave (base = `asdlc/<id>`,
   `packet` = its packet). Slices of one wave run side by side: put the same step of all slices
   into ONE message of parallel Agent calls (all e2e-authors, then all test-authors, …), each with
   its own worktree. feature-run's step 6 (human approval) is deferred to step 6 below; its
   round-3 escalations still STOP the affected slice, and its dependents wait.
   After a slice reaches feature-run step 5 with pass:
   ```bash
   $PY tools/asdlc/validate_plan.py plans/<id> --audit plans/<id>/wave<N>-task<M>-<slice>.md --base <slice base sha>
   git -C $WT merge --no-ff asdlc/<slice>     # local integration branch only
   $PY tools/devenv/agora_env.py up <id> --slices plans/<id>/slices.yaml --src $WT
   $PY tools/devenv/agora_env.py e2e <id> <slice's .feature paths>
   ```
   The initiative env `<id>` (its own compose project, images `:<id>`) is rebuilt after each merge;
   only changed services are rebuilt and each rebuild replaces the previous image. A red slice
   e2e goes back to the task that owns the scenario.
   Audit fail (files outside the write-set) → back to that slice's implementer, counts as a round.
   A merge conflict means the write-set analysis was wrong → STOP (human).
4. **Converge** in `$WT` (branch `asdlc/<id>`), all must pass:
   ```bash
   make -C e2e features-check VENV=$ROOT/e2e/.venv/bin/
   $PY tools/devenv/agora_env.py e2e <id> <every slice's .feature paths>   # the full suite runs on main after merge (step 7)
   for s in <slices>; do $PY e2e/scripts/spec_sync.py $s --strict; openspec validate $s --strict; done
   $PY tools/asdlc/cross_change_check.py --slices plans/<id>/slices.yaml
   ```
   Plus the CI of the changed parts: `python3 tools/ci/push.py` (`docs/asdlc/ci.md`), and `tools/asdlc/ci_local.sh specs features repo`.
   Plus the `docs-sync` skill on `main..asdlc/<id>` (READMEs match the landed code).
   Then ONE message: `feature-reviewer` per change and `privacy-reviewer` for each change routed `pii`.
5. **Preview env (CI/CD stand-in), once the PR is open and before the human merges.** Same chart and
   `services/<svc>.yaml` files as the `marketplace` cluster, with `envs/e2e.yaml` on top, deployed by ArgoCD on the local kind cluster into namespace `e2e-<id>` (own infra):
   ```bash
   $PY tools/devenv/agora_env.py down <id>                               # free RAM: the compose env is done
   $PY tools/devenv/agora_env.py preview up <id> --slices plans/<id>/slices.yaml --src $WT [--ui]
   $PY tools/devenv/agora_env.py preview e2e <id>                         # smoke
   $PY tools/devenv/agora_env.py preview e2e <id> <slice .feature paths that only use BASE_URL/GATEWAY_URL>
   ```
   Scenarios that need `docker exec`, container restarts or compose overlays stay on the compose env.
   A red preview (chart/values/env drift) blocks the merge like a red e2e.
6. **STOP — human.** Present: wave table, per-slice task/round summary, converge gate table,
   feature-reviewer tables, privacy verdicts, `NEEDS_HUMAN` tags (auth/payment/pii/release routing),
   and the archive order (= build order). The human decides merge of `asdlc/<id>`, push, and
   `openspec archive <slice>` per slice. Never do these yourself. Log `run_done`.
7. **After the human merged.** The merge starts the CI, which deploys nothing; `dev` and `staging` follow with the skill `release`, when the human asks. Then (main env = compose project `agora`, like prod):
   ```bash
   $PY tools/devenv/agora_env.py promote                 # rebuild only services changed since the last promote, recreate them, drop old images
   $PY tools/devenv/agora_env.py e2e main --all          # full regression on main
   $PY tools/devenv/agora_env.py down <id>               # initiative env: containers, volumes, :<id> images
   $PY tools/devenv/agora_env.py preview down <id>       # Argo prunes e2e-<id>; then `make -C infra/cluster cluster-down` if nothing else uses kind (stops it, keeps the data; never `cluster-delete` without the human)
   ```
   Then the `dev-cleanup` skill (slice and integration worktrees, branches, build cache). Once every slice is
   archived, move the live points to `BACKLOG.md` and delete `plans/<id>/` (rule: `docs/agents/project.md`, Tracker). A
   regression on main → fix forward or revert; bisect by merge commit to find the slice.

## Failure handling
- A slice escalates (3 rounds) → finish independent slices of the wave, hold its dependents,
  report at step 6 or earlier if nothing else can progress.
- Initiative env cannot start (`agora_env.py up` fails: missing main image, busy port) → steps 1-3
  continue up to unit level; e2e is marked `e2e=not run (env down)`.
- Spec defect found while building → do not patch the spec here; run `spec-clarify` (human),
  update LOCK.md digest only after the human re-approves that slice.

## Guardrails
- Contract slices strictly first and alone; a consumer never starts before its contract merged into `asdlc/<id>`.
- Parallel only where `validate_plan.py` says write-sets are disjoint; WIP limit =
  `$PY tools/asdlc/asdlc_config.py --get wip_limit` slices in flight.
- No commit to the user's branch, no push, no archive, no `git checkout/stash/reset` in the main tree.

## Outputs
Packets + state in `plans/<id>/`, branch `asdlc/<id>` with all slices merged and green, metrics
jsonl, and the step-6 approval table.

---
name: wave-build
description: Build one wave of an approved plan (plans/<id>/), from one worktree per package to one gated draft PR and a wave record. Use when the owner says to build, start or continue a wave or its packages ("làm đợt N", "build wave N").
license: MIT
metadata:
  author: asdlc-v2
  version: "1.0"
---

# wave-build: packages in parallel, one integrated PR, one record

A **package** is one entry of the plan with steps, proof, dependencies and touched files. A **wave** is a set of packages that can be
built at the same time. A **lane** is one package in its own worktree and branch. The main session is the **integrator**.

Files: [RULES.md](RULES.md) (read by every lane agent), [wave.js](wave.js) (the Workflow), [RECORD.md](RECORD.md) (template of the wave
record), `tools/asdlc/wave/` (`setup.sh`, `gate.sh`, `e2e.sh`, `buildlock.sh`).

## Start conditions
All three hold, else stop and say which one does not:
1. The owner approved the plan, and its "Status" or "Approved" lines say so.
2. The PR of the wave before is merged, and its record has an outcome for every lesson. The owner can allow an early start of packages whose
   files the open wave does not touch.
3. No other session uses Docker or the feature env (`agora_env.py ls`, `ListAgents`). If one does, agree on the order first.

## Steps
1. **Choose the lanes.** Take the packages of the wave from the plan. Compare their "Touches" lists: two packages that edit the same
   file, apart from the shared additive files (`FEATURES.yaml`, READMEs, `tools/asdlc/floor.yaml`), go into one lane or different waves. Recheck
   each package against the current `origin/main`, because designs age.
   Done when every package has a lane, or a reason to wait.
2. **Prepare.** For each lane `git worktree add ../agora-w<N>-<topic> -b <branch> origin/main`, then
   `SRC=<checkout with dependencies> tools/asdlc/wave/setup.sh <worktree>...`.
   Done when it prints `ready` with `dirty=0` for every lane.
3. **Build, review, fix.** Tell the owner the number of agents (build stages + up to 3 reviews + up to 2 fixes per lane) and an
   estimated time. Copy `wave.js` into the scratchpad of the session, because the Workflow
   tool reads scripts only from the folders of the session, and run it with `scriptPath` = that copy and `args`:
   ```json
   {"wave": 4, "plan": "plans/<id>", "base": "<sha of origin/main>", "note": "<what else runs now>",
    "lanes": [{"key": "T2", "wt": "/abs/agora-w4-reset", "br": "feat/password-reset",
               "stages": ["Build package T2 completely, test-first, including the e2e files."],
               "lens": "<how this package can fail: races, money, access, leaks>"}]}
   ```
   Split a package into a backend and a web stage when one agent cannot finish it. Write the `lens` per lane; it steers the review.
   Done when every lane returns `stopped: null`. Settle any other value yourself or with the owner; `rounds` means that findings are open after round 3.
   To go on after a stop, start a new run with only the unfinished lanes: `built` holds the stages that are done, `reports` their reports, and `stages` what is
   left (`[]` goes straight to the review). `resumeFromRunId` matches calls by order, so with several lanes it repeats finished reviews.
4. **Integrate.** Create `../agora-w<N>-int` on `feat/<id>-wave-<N>` from `origin/main`, run `setup.sh`, and merge the lanes with `--no-ff`
   in the order of the plan. Merge manifests by entry id. Every lane changes the feature counts in the unit READMEs, so recount them after the last merge. Work through every `open` and `deviations` line of the reports. Raise the floor once:
   `units.py --update-floor`.
   Done when every line has an outcome.
5. **Gate** the merged tree, light jobs first:
   ```bash
   tools/asdlc/wave/gate.sh <int worktree> specs features repo proto
   tools/asdlc/wave/gate.sh <int worktree> go python web tests-asdlc tdd
   ```
   Add the secret scan of the new commits (`docs/asdlc/README.md`, section 10, says why `security --docker-tools` proves nothing in a worktree).
   Then `python3 tools/ci/push.py` in the integration worktree: only its result opens the push to GitHub.
   Done when all jobs pass on the commit that will be pushed and the CI is green on it. A later code change repeats both.
6. **Full e2e** on a feature env built from the integration worktree: `agora_env.py up <env> --src <int worktree> --services <every unit>`,
   then `tools/asdlc/wave/e2e.sh <int worktree> <env>`. Give the owner an estimated time first. It needs about 20 GB of free disk; the Go build cache is the first thing to clean
   (`go clean -cache`, when no session builds). Rerun a red scenario alone, then compare it with `main`,
   and fix the cause. Run it while no heavy gate job runs.
   The script prints what it leaves out. When the wave touches recovery, flags, metrics, dashboards, traces or `eval`, also run its part `ops`
   (the operations suite: it stops and recreates services, so run it alone). It starts Langfuse and stops it afterwards.
   Done when each scenario is green or its failure is proven on `main` too.
7. **Close the changes.** Tick `tasks.md`, `openspec archive <change> -y` for each finished change on the integration branch, run the
   `docs-sync` skill, then the gate jobs `specs features repo` again.
8. **Record.** Copy `RECORD.md` to `plans/<id>/run/wave-<N>.md` and fill it in.
   Done when every section has content or `none`, and every lesson has an outcome.
9. **PR.** Push and open one draft PR with the gate and e2e results. Then **stop**: the owner merges, or says so for this wave.
10. **After the merge.** The CI builds the merge and releases `dev` with its e2e; a red e2e is fixed with a new PR. `staging` gets the wave with the skill `release`, only when the owner asks. Take the env down (`agora_env.py down <env>`), run `dev-cleanup`, and update the status in the plan. After the
    last wave, move live points to `BACKLOG.md` and delete `plans/<id>/`.

## Learning
A lesson is something that cost time or let a defect through. It ends in exactly one place, in this order of preference: a check in `tools/asdlc/` or a
test, a line in `RULES.md`, an ADR or `AGENTS.md` change that the owner approves, or `dropped` with a reason. `RULES.md` changes only between waves,
so that all lanes of a wave follow the same text.

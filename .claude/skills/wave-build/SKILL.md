---
name: wave-build
description: Build one wave of an approved plan (plans/<id>/), from one worktree per package to one draft PR with a green CI and a wave record. Use when the owner says to build, start or continue a wave or its packages ("làm đợt N", "build wave N").
license: MIT
metadata:
  author: asdlc-v2
  version: "1.0"
---

# wave-build: packages in parallel, one integrated PR, one record

A **package** is one entry of the plan with steps, proof, dependencies and touched files. A **wave** is a set of packages that can be
built at the same time. A **lane** is one package in its own worktree and branch. The main session is the **integrator**.

Files: [RULES.md](RULES.md) (read by every lane agent), [wave.js](wave.js) (the Workflow), [RECORD.md](RECORD.md) (template of the wave
record).

## Start conditions
All three hold, else stop and say which one does not:
1. The owner approved the plan, and its "Status" or "Approved" lines say so.
2. The PR of the wave before is merged, and its record has an outcome for every lesson. The owner can allow an early start of packages whose
   files the open wave does not touch.
3. No other session changes the same files (`ListAgents`). If one does, agree on the order first.

## Steps
1. **Choose the lanes.** Take the packages of the wave from the plan. Compare their "Touches" lists: two packages that edit the same
   file, apart from the shared additive files (`FEATURES.yaml`, READMEs), go into one lane or different waves. Recheck
   each package against the current `origin/main`, because designs age.
   Done when every package has a lane, or a reason to wait.
2. **Prepare.** For each lane `git worktree add ../agora-w<N>-<topic> -b <branch> origin/main`; a git hook gives it the dependencies.
   Done when it prints `ready` for every lane.
3. **Build, review, fix.** Tell the owner the number of agents (build stages + up to 3 reviews + up to 2 fixes per lane) and an
   estimated time. Copy `wave.js` into the scratchpad of the session, because the Workflow
   tool reads scripts only from the folders of the session, and run it with `scriptPath` = that copy and `args`:
   ```json
   {"wave": 4, "plan": "plans/<id>", "base": "<sha of origin/main>", "index": "/abs/agora-index", "note": "<what else runs now>",
    "lanes": [{"key": "T2", "wt": "/abs/agora-w4-reset", "br": "feat/password-reset",
               "stages": ["Build package T2 completely, test-first, including the e2e files."],
               "lens": "<how this package can fail: races, money, access, leaks>"}]}
   ```
   Coders run as `lean-coder` (Sonnet, low effort) and reviewers as `lean-reader`, from `~/.claude/agents`: they start with about 12,000 tokens and not
   100,000, because they load no connectors, skills or browser tools. Without these files the lanes run with the default agent. Use the same two types with
   `agentType` in every other Workflow that reads or writes code, and keep the default agent only for a step that needs another tool.
   `index` is a checkout of `origin/main` with a `.codegraph/` index. Before a wave bring it to `origin/main` and run `codegraph sync` there; leave `index` out when there is none.
   Split a package into a backend and a web stage when one agent cannot finish it. Write the `lens` per lane; it steers the review.
   Done when every lane returns `stopped: null`. Settle any other value yourself or with the owner; `rounds` means that findings are open after round 3.
   To go on after a stop, start a new run with only the unfinished lanes: `built` holds the stages that are done, `reports` their reports, and `stages` what is
   left (`[]` goes straight to the review). `resumeFromRunId` matches calls by order, so with several lanes it repeats finished reviews.
4. **Integrate.** Create `../agora-w<N>-int` on `feat/<id>-wave-<N>` from `origin/main` and merge the lanes with `--no-ff`
   in the order of the plan. Merge manifests by entry id. Every lane changes the feature counts in the unit READMEs, so recount them after the last merge. Work through every `open` and `deviations` line of the reports.
   Done when every line has an outcome.
5. **Close the changes.** Tick `tasks.md`, run `openspec archive <change> -y` for each finished change on the integration branch and the `docs-sync` skill.
6. **Tests with real stores.** When SQL, locks, migrations or money changed: `make check UNIT=<unit>` for each of these units. The CI starts no store.
   Done when no test failed and no store test was skipped.
7. **CI.** `git push -u origin <branch>` in the background. It waits for the CI of the merged tree and refuses a red one. The e2e runs on `dev` after the merge.
   Done when the push went through. A later code change needs a new push.
8. **Record.** Copy `RECORD.md` to `plans/<id>/run/wave-<N>.md` and fill it in.
   Done when every section has content or `none`, and every lesson has an outcome.
9. **PR.** Push the record and open one draft PR with the results. Then **stop**: the owner merges, or says so for this wave.
10. **After the merge.** The CI builds the merge and releases `dev` with its e2e; a red e2e is fixed with a new PR. `staging` gets the wave with the skill `release`, only when the owner asks. Run `dev-cleanup`, and update the status in the plan. After the
    last wave, move live points to `BACKLOG.md` and delete `plans/<id>/`.

## Learning
A lesson is something that cost time or let a defect through. It ends in exactly one place, in this order of preference: a check in `tools/asdlc/` or a
test, a line in `RULES.md`, an ADR or `AGENTS.md` change that the owner approves, or `dropped` with a reason. `RULES.md` changes only between waves,
so that all lanes of a wave follow the same text.

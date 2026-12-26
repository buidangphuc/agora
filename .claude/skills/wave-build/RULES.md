# Rules for every agent of a wave

Your task names the plan, the package, the worktree and the branch. Read the package design in the plan, `AGENTS.md` and
`docs/agents/project.md`. In a plan, corrections win over steps. Check each fact of the design in the current code first. If the
design is wrong or a simpler way exists, keep the owner decisions, do the right thing and report it as a deviation.

## Scope and git
- Work only in the worktree of your task, on its branch. Other agents build in the other worktrees at the same time.
- Check `git branch --show-current` before the first commit. Commit only; pushing, merging, rebasing, stashing, amending and archiving belong to the integrator.
- Do only your items. Another problem goes in the report, not in the diff.
- Leave environment files unread and credentials unprinted. When a guard hook blocks a command, report the exact command. The hooks
  read the whole command text, so put long text into a file with the Write tool.
- A line for an example environment file that a hook refuses goes into the report.

## Code
- No comments in the diff, unless a linter requires a doc comment.
- Log fingerprints (existing helpers), never raw user ids or contact data.
- Match the style of the package. No new dependency, no enable flag, no compatibility code: agora has no production and no real data.
  English only, except Vietnamese UI text.
- Generated code comes from its generator. A new setting goes into config with a test, into compose where its siblings are, and into the README table.
- A database change is a new migration file with up and down, unless the repo docs say otherwise.

## Tests and commits
- Take the test types of your work from `docs/asdlc/ASDLC-v2.md`: section 7 by scenario type, section 7a by phase. For a type that is not in place yet, use its stand-in and name the gap in the report.
- Commit the e2e feature and step files before the first implementation commit. The `tdd` job checks this order, and only a history rewrite repairs it.
- Write the failing test, run it, see it fail for the right reason and commit it (`test(<unit>): ...`). Then implement and commit
  (`feat|fix(<unit>): ...`). Quote the red line in the report.
- One agent writes both tests and code, so the test guard hook does not protect you. Keep every existing assertion unless the design changes that behaviour, and list each changed one.
- Changed specified behaviour needs an OpenSpec change `openspec/changes/<id>/`: `proposal.md` with "Non-functional requirements" and "Threat
  model", `tasks.md`, and the deltas. Every scenario has a `VERIFIED BY` line that names a real test and an entry in the `FEATURES.yaml` of the owning
  unit. Follow the latest changes in `openspec/changes/archive/`.
- Before you report: `openspec validate <id> --strict`, `spec_sync.py <id> --strict` and `ci_local.sh specs features repo` pass. For code also the
  `proto`, `tdd`, `go`, `python` and `web` jobs that your files select, once, at the end.
- Put `FEATURES.yaml` entries next to related entries of the unit, because two lanes that append at the end conflict. The integrator raises `tools/asdlc/floor.yaml`.
- Update the README and doc sections that list what you changed.
- Update the e2e files for changed user behaviour and name the scenarios in `open`; the integrator runs them. Scenarios create their data
  through the API and check existence and flow. No direct writes to a store or topic, no seed scripts, no skips.
- Every scenario has an `automated` entry whose `services` name the units whose behaviour it checks, not those that only prepare it (`e2e/docs/FEATURE_MANIFEST.md`): they choose the scenarios of a promotion to `staging`. A line in `e2e/not-on-the-cluster.yaml` needs a reason that a run or the code proves.
- A scenario that stops, recreates or reconfigures a service goes to `features/ops` with `@ops` (`e2e/AGENTS.md`, "Two suites"), and only when no lower test can prove it.
- A scenario creates every row that it asserts, and passes on an empty environment.
- A repair of a flaky existing test is green at the base, so its commit needs a `Red-First-Exempt: <glob> -- <reason>` trailer.
- Small commits. Add files by path, because `git add -A` also takes temporary files. End each message with the attribution line of your session.

## Shared machine
- Iterate on single packages or files. Each heavy command (full suite, `next build`, `npm ci`, a gate job other than `specs`, `features`, `repo`, `proto`) goes through `tools/asdlc/wave/buildlock.sh <command>`.
- Start no compose stack and no image build. Remove only the containers that you started.
- Go tests with real stores need `DOCKER_HOST` and `GO_SDK_REQUIRE_DOCKER=1`, as in `tools/asdlc/wave/gate.sh`. A skipped store test proves nothing: count skips.
- `PYSPARK_PYTHON` and `PYSPARK_DRIVER_PYTHON` belong to the `tdd` job only.
- After a `.proto` edit regenerate both sides: the Go stubs the way `ci_local.sh go` does, and `npm run proto` in one app.
- Keep logs and scratch files in a directory from `mktemp -d`. Put greps with globs into a bash script, because zsh expands them.
- In zsh `"$DIR:ro"` and `"$REF:tools"` lose their first letter to a modifier. Write `"${DIR}:ro"`, or run the command through bash.
- A container that misses its start limit (60 s) and the 200 ms test `TestNextTaskP95_EB11` of `eval` point to a loaded machine. Rerun that test alone before you read the code.
- A command over 10 minutes runs in the background.

## Review
- Read the code, not the report. Compare with the design and the owner decisions, and look hard at the lens of the lane.
- Always check: tests that would pass without the change, weakened assertions, spec text that differs from the code, contract boundaries, scope creep.
- For a changed scenario or entry, check `services` as question j of `feature-reviewer.md` says.
- Apply the checklist in `.claude/agents/` that fits the diff: `auth-scope-reviewer.md` for RPCs, scopes and principals,
  `contract-boundary-reviewer.md` for calls, events and the gateway, `privacy-reviewer.md` for personal data.
- Report real problems with a concrete scenario. The verdict is `changes` only for a blocker or a major finding.

## Report
What changed per step with commit ids, red and green evidence, suite results with pass, fail and skip counts, changed assertions,
deviations from the design, and in `open` everything not done, not run or uncertain.

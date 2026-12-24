# Wave 4a of after-track-d

Built 2026-12-24 to 2026-12-25. Base: `main` 4e7ab86af. Three packages that share no file with the open branches of other sessions, so that they could
be built next to package V1. The rest of wave 4 (T2, T6, M6, T8 change C) waits for the test branches in identity, listing and order.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| K6 | vietnam-business-day | 1 | none, 2 minor | Shared package `packages/go/pkg/vntime`; the rule for days is a capability of its own |
| F1 | ga4-import-catch-up, listing-replay-ends | 2 | A hanging GA4 day blocked the pass; a lost group session of the replay was not a failure | The replay delta is in `item-attributes`; the 20 s rule needs every open partition to be assigned |
| T8 change A | remove-ai-scaffolding | 1 | none, 4 minor | The telemetry that only completions used went too; `ai` lost its network access to `modelserve`; the eval threshold is 100 % |

## Results

Code commit a333a4c14. After it only specs, plans, this record, the skill and one tooling test changed.

| Check | Result (pass, fail, skip) | Time |
|---|---|---|
| `specs`, `features`, `repo`, `proto`, `tdd`, `python`, `web`, `tests-asdlc` | PASS | 1 h 8 min with `go` |
| `go`, all 17 suites | 15 PASS, 2 red on a loaded machine: `TestNextTaskP95_EB11` (red on `main` too, see PR 166) and `TestMarksGetTheirOwnTimeout` (4 of 4 green alone) | |
| e2e, parallel | 504 passed | 14 min |
| e2e, overlays | 26 passed | 6 min |
| e2e, destructive | 64 passed, 1 failed, green in 3 of 3 reruns | 32 min |
| e2e, Langfuse | 9 passed, 2 failed without the worker, green with it | 13 min |
| GA4 catch-up by hand | The missing day 2026-12-22 was imported after a restart, without the CLI | |

This run also covers the serial and overlay scenarios that wave 3 left out.

Not run, and why: `needs_next_dev` scenarios (no web screen changed), the two finetune image tests (finetune did not change), a real BigQuery export (no GA4 property).

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| `test_kyc_queue` compares a creation time cut to the second with a screen that probably rounds to the millisecond first, so it fails when the time is just before a full second | e2e, destructive part | Review of the scenario | It needs a creation time in the last half millisecond of a second |
| `setup.sh` copied Go stubs of an older contract into new worktrees | First Go run of V1 | The test of `setup.sh` | There was none; PR 166 adds the fix and the test |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| Two judge scenarios need the Langfuse worker, which a new environment does not have yet | rule | `SKILL.md`, step 6, with the command |
| Resuming a stopped run would have repeated finished reviews | check | `wave.js` takes `built` and `reports`; `test_wave.py` |
| The Go build cache grew to 70 GB, partly from `-race` builds, and left 13 GB of disk | rule | `SKILL.md`, step 6 |
| The KYC time check should compare rounded times | dropped here | Sent to the session that reworks the e2e suite |

# ASDLC v2: how AI agents build this repository

**ASDLC** is an _Agentic Software Development Life Cycle_: a standard for letting AI coding agents build and
maintain a large multi-service system without the system drifting, breaking its own rules, or passing tests that
prove nothing. The marketplace in this repository ([overview](../../README.md)) is its testbed. It is big and coupled
enough that unstructured "prompt and hope" development fails quickly.

State on 2026-12-26:

| | |
|---|---|
| System | **29** units in [`units.yaml`](../../units.yaml), 21 of them in **10** bounded contexts |
| Commits | **7,479**, of which **6,108** are co-authored by an agent |
| Requirement changes run through the lifecycle | **433** archived OpenSpec changes, **288** capability specs |
| Scenarios with a machine-readable contract (`FEATURES.yaml`) | **9,344**: 271 `automated` end to end, 9,073 `not-testable` end to end (proven by unit or integration tests) |
| End-to-end suite | **176** scenarios in **146** `.feature` files, 7 of them in the operations suite; run in a parallel and a serial part |
| Environments | `dev` and `staging` on a local kind cluster, each with all **18** services of the chart; there is no prod |
| Gates | CI per part before a push; **10** jobs of `ci_local.sh` and two more by hand; reviewer checklists for the spec, task and feature gates, based on published standards |

Process source of truth: [`ASDLC-v2.md`](ASDLC-v2.md); where this page differs, that file wins. One-page start:
[`docs/ONBOARDING.md`](../ONBOARDING.md).

---

## 1. Why an ASDLC

Agents scale the **output** of engineering: more code, more services and more changes per day.
They do not scale **correctness** on their own. Without a lifecycle, a system of many units fails in
predictable ways:

| Failure mode | What it looks like | Where ASDLC v2 stops it |
|---|---|---|
| Layer drift | A service exists but is missing from compose, the port map or the context map; a call between units is not declared; a second copy of a `.proto` file | `repo_doctor` (job `repo`, by hand) + the `drift-check` hook |
| Boundary violations | The frontend calls a service directly; a service reads another service's DB | `AGENTS.md` rules + `contract-boundary-reviewer`, routed by path glob |
| Contract forks | Generated code edited by hand to "make it compile" | `guard-generated` hook; `buf lint`/`breaking` (CI of `contracts`) |
| Vague requirements | Specs that cannot be tested or contradict another team's change | EARS lint, Spec gate (ISO 29148), `cross_change_check`, **human lock** before build |
| Tests written to match the code | Green suites that were never red | Test author ≠ implementer (`guard-tests` hook) + **red-first proof** (job `tdd`, by hand) |
| Tests that test mocks | Green suites that never touch the system | `no_self_mock.py`; black-box e2e on the real stack |
| Reviewer fatigue | One LLM pass over a whole diff misses things | Per-question checklist gates, script first, LLM only for what is uncertain |
| Unproven releases | Pods run, but the shop does not work | A release to `dev` is followed by the e2e of its services, and a red one is fixed forward; a promotion to `staging` is healthy only after it. An unhealthy release is replaced by the last healthy one |

## 2. The lifecycle (10 phases)

Plans are built in **waves** by default (skill `wave-build`): packages in parallel worktrees, each built, reviewed and fixed, then one
integrated branch with the gate, the full e2e, one PR and a record of lessons. The diagram, the table and the roles below show the
older **initiative** route with a signed spec lock. [`ASDLC-v2.md`](ASDLC-v2.md) sections 1 and 5 compare the two. Phases 8 and 9 are the same for both.
The rules of each phase are in section 2a.

```mermaid
flowchart LR
  I["1 · Initiative<br/>plans/&lt;id&gt;/ slices.yaml"] --> S["2 · Specify<br/>one change per slice<br/>(team-spec-author ∥)"]
  S --> G1{"Spec gate<br/>+ HUMAN LOCK"}
  G1 --> P["3 · Plan<br/>disjoint write-sets,<br/>contract first"]
  P --> B["4 · Build<br/>e2e red → unit red →<br/>code → green"]
  B --> V["5 · Verify<br/>gate"]
  V --> R{"6 · Review<br/>Feature gate"}
  R --> M["7 · Integrate<br/>draft PR · archive ·<br/>the owner merges"]
  M --> CI["8 · Release<br/>CI: build,<br/>keep the green build"]
  CI -- "by itself" --> DEV["dev<br/>healthy, then e2e"]
  DEV -- "form or deploy.py" --> ST["staging: pending<br/>same commit and settings"]
  ST --> E{"e2e of the released services<br/>over the public hosts"}
  E -- "red twice" --> BACK["last healthy<br/>releases come back"]
  E -- green --> O["9 · Operate<br/>health · runbooks"]
  BACK -. "fix through a PR" .-> B
  O --> L["10 · Learn<br/>metrics → rules"]
  L -.-> I
```

| # | Phase | Artifact | Exit gate | How |
|---|---|---|---|---|
| 1 | Initiative | `plans/<id>/00-spec.md`, `slices.yaml` (owner, `depends_on`, `uses`/`provides`) | DAG acyclic, write-sets valid | skill `initiative-plan`, `validate_plan.py` |
| 2 | Specify | `openspec/changes/<slice>/` with NFR, Data classification, Threat model, EARS delta spec | strict validate, `spec_lint`, `cross_change_check`, Spec gate, **human signs `LOCK.md`** | `team-spec-author` ×N, `spec-quality-reviewer`, `spec-clarify` |
| 3 | Plan | code track per unit + e2e track | write-sets disjoint; a proto change lands first, alone | `validate_plan.py` |
| 4 | Build | e2e red → per task: unit red → code → green → e2e green | Task gate per task | skill `feature-run` (`e2e-author` → `test-author` → `implementer` → `task-reviewer`) |
| 5 | Verify | the result `ci` of the pushed commit | every job of the changed parts green | `python3 tools/ci/push.py --github` ([ci.md](ci.md)) |
| 6 | Review | verdict table per `FEATURES.yaml` entry | Feature gate: every entry passes | `feature-reviewer` (+ `privacy-reviewer` when routing flags PII) |
| 7 | Integrate | draft PR with the results of the CI and the e2e; change archived; one fix = one commit | full e2e green; the owner merges | the owner: merge; `openspec archive` |
| 8 | Release | green build in `ci/builds`, then a release file per context in `dev` and in `staging` | the readiness questions (SRE PRR) in the skill; `dev` healthy and its e2e green; in `staging` the e2e of the released services green; rollback tried once | the CI builds and releases `dev` after the merge; skill `release`, the form `deploy` or `tools/devenv/deploy.py <env> <context>` ([release.md](release.md)) |
| 9 | Operate | health, logs, runbooks | the release stays Healthy; no release is `pending` | `make -C infra/cluster status`, `incident-triager` (read-only), [`docs/runbooks/`](../runbooks) |
| 10 | Learn | proposed `AGENTS.md` / ADR diffs from incidents and metrics | human approves | `tools/asdlc/metrics.py` vs `metrics/baseline.json` |

**Red-first proof** (`tools/asdlc/red_first.sh`, job `tdd`, by hand): new unit/integration tests are
copied onto the merge-base and must **fail** there, then **pass** at HEAD. For e2e the proof is
commit order: the `.feature`/steps commit must precede the first implementation commit.

## 2a. Rules by phase

Every rule of the lifecycle, what enforces it and what happens when it is broken. "Nothing: discipline" means that no script, test or hook
notices: the person or agent must know the rule. "Reviewer" is a reviewer agent; its verdict counts only when somebody starts it. A job name is a
job of `tools/asdlc/ci_local.sh`, which runs only by hand: nothing stops a push when somebody does not run it. Tests without a folder are in `tools/asdlc/tests`, those marked (g) in
`infra/gitops/tests`; no CI runs them (jobs `tests-asdlc`, `repo`). Change a rule and its row here in the same PR.
The git hooks are on after `tools/githooks/install.sh`; a Claude Code session runs it at its start. "Agents only" means that a person in a terminal is not stopped.

### Phase 1: Initiative

| Rule | Enforced by | When broken |
|---|---|---|
| Work starts from a plan that the owner approved | start conditions of the skill `wave-build`; `initiative-build` needs a signed `LOCK.md` | the skill stops |
| A slice has an owner, an acyclic `depends_on`, and `uses` that another slice or the contract provides | `cross_change_check.py` (`specs`, by hand) | red job, when run |
| `00-spec.md` has a `## Locked` line and no `[UNRESOLVED]` | `validate_plan.py` (`repo`, only for plans with `slices.yaml`) | red job |
| A package of a wave names goal, steps, proof, dependencies and touched files | nothing: discipline | lanes collide, or nobody can say when it is done |
| At most 3 open changes (`solo`), 5 (`team`) | nothing: discipline; `asdlc_config.py` checks only that the number is valid | open changes pile up and age |
| A new service has a reason from ADR-0020 or ADR-0026 and an ADR | nothing: discipline; the skill `new-go-service` asks | one more service to run in two environments |
| Open work without a plan is in `BACKLOG.md` only | nothing: discipline | a point is lost or done twice |

### Phase 2: Specify

| Rule | Enforced by | When broken |
|---|---|---|
| Changed behaviour starts with an OpenSpec change | the hook `pre-push` prints a note when code of a unit changed without one; it blocks nothing | the specs describe another system |
| A change is valid, and its proposal has NFR, Data classification and Threat model | `openspec validate --strict`, `spec_lint.py` (`specs`, by hand) | red job, when run |
| A requirement says SHALL or MUST and has a scenario with WHEN and THEN; an added one has an error scenario | `spec_lint.py` (`specs`, by hand) | red job, when run |
| A scenario is testable in one way only | `spec-quality-reviewer`, skill `spec-clarify` | back to the author; after 3 rounds a human decides |
| No two slices change one requirement | `cross_change_check.py` (`specs`, by hand) | red job, when run |
| A scenario has the lowest test level that can prove it | nothing: discipline (levels: `openspec/config.yaml`) | slow e2e that proves what a unit test can |
| Every scenario has a `FEATURES.yaml` entry with an e2e or a named lower test | `spec_sync.py --strict` (`specs`, by hand), when all tasks are ticked or the change is archived | red job, when run |
| Initiative route: the spec does not change after the lock | digest in `LOCK.md`, checked by the skill `initiative-build` | the build does not start; the owner signs again |

### Phase 3: Plan

| Rule | Enforced by | When broken |
|---|---|---|
| Packets or lanes of one wave write different files | `validate_plan.py` (`repo`, by hand) for initiatives; the integrator for waves | red job, when run; in a wave, merge conflicts |
| A contract change lands first and alone | order of `initiative-build`; else nothing: discipline | consumers build against a contract that still moves |
| Every task names the tests that prove it | `validate_plan.py` wants a `## Verify` section in a packet; else nothing: discipline | red job; else a task without proof |

### Phase 4: Build

| Rule | Enforced by | When broken |
|---|---|---|
| A new test fails at the base and passes at the head; changed code has a test | `red_first.sh` (`tdd`, by hand) | red job, when run |
| The e2e files are committed before the first code commit | `red_first.sh` (`tdd`, by hand) | red job, when run; only a rewrite of the branch repairs it |
| A test that only follows a dependency or a move has the trailer `Red-First-Exempt: <glob> -- <reason>` | `red_first.sh` (`tdd`, by hand) | red job, when run, "green at base" |
| Initiative route: the implementer changes no test | hook `.claude/hooks/guard-tests.sh` | the call is blocked; a script that writes a test is not noticed |
| Wave route: every changed assertion is listed in the report | the reviewer of the lane | a weaker test hides a defect |
| No test mocks a service of our own | `no_self_mock.py` (`tdd`, by hand) | red job, when run |
| Every e2e scenario outside `@ops` has an `automated` entry with `covered_by` | `e2e/scripts/features.py --strict` (`features`, by hand) | red job, when run |
| An app entry with `covered_by` names a backend unit besides `gateway`, or sets `no_backend: true` | `features.py --strict` (`features`, by hand) | red job, when run |
| `services` names the units whose behaviour the scenario checks, not those that only prepare it ([rule](../../e2e/docs/FEATURE_MANIFEST.md)) | `feature-reviewer` | a release skips the scenario, and a broken release is not noticed |
| A line of `e2e/not-on-the-cluster.yaml` names a real scenario and a reason | `features.py --strict` (`features`, by hand) | red job, when run |
| That reason is proven by a run on the cluster or by the code | `feature-reviewer` | the scenario never runs on the cluster, and nobody misses it |
| A scenario creates its data through the API and uses only public hosts: no docker, SQL or Kafka | nothing: discipline (`e2e/AGENTS.md`) | green on compose, red on `dev` |
| A scenario that stops or reconfigures a service is in `features/ops` with `@ops` | `e2e/scripts/tests/test_ops_suite.py`: folder and marker agree; that it belongs there: discipline; by hand | red job, when run; else it breaks `dev` for the others |
| Generated code is not edited | hook `guard-generated.sh`, agents only; the CI generates the stubs again | the call is blocked; a manual edit is lost |
| `.proto` files are only in `contracts` | `repo_doctor.py` (`repo`, by hand) | red job, when run |
| A contract change is additive | `buf lint`, `buf breaking` in the CI of `contracts` | red job |
| A call between units is declared in `units.yaml` | `repo_doctor.py` (`repo`, by hand), `test_config_agreement.py` (g) | red job, when run |
| A service uses only its own database | `repo_doctor.py` compares the database names; code: `contract-boundary-reviewer` | red job, when run; else hidden coupling |
| A context uses no code of another context | `tools/devenv/pipeline.py check` (`repo`, by hand) | red job, when run |
| The apps call only the gateway, and the gateway holds no business logic | `contract-boundary-reviewer` | blocking finding |
| An RPC with protected data has a scope gate | `auth-scope-reviewer` | blocking finding; without the review, open data |
| An admin mutation writes its audit event first and fails closed | nothing across services: tests of each unit, reviewer | an admin action without a trace |
| A merged migration never changes; a new one has the next number and only safe SQL | `sql_check.py` (`repo`, by hand) | red job, when run |
| The previous image still runs after a migration | nothing: discipline; question a of the skill `release` | a rollback or a red promotion starts old code on a schema that it cannot use |
| A new setting is in config, compose and chart | `test_config_agreement.py` (g), by hand | red job, when run |
| Mock data only for `payment`, and no real money | `test_no_deployed_manifest_sets_reflection_or_mock_data` (g); the strict mode of the Go SDK, by hand | red job, when run; the service does not start |
| A new service is complete | table in the skill [`new-go-service`](../../.claude/skills/new-go-service/SKILL.md), step 9 | see there |
| READMEs and docs say what the code does | `repo_doctor.py` only for env tables and the port table; else the skill `docs-sync`: discipline | the next agent follows a wrong text |

### Phase 5: Verify

| Rule | Enforced by | When broken |
|---|---|---|
| The CI is green on the commit that is pushed to GitHub; documents need nothing | git hook `tools/githooks/pre-push`, `gate_stamp.sh`; `tools/ci/push.py` writes the result | the push is refused. A commit whose subject starts with `wip` is a backup and passes |
| The hooks stay on | hook `.claude/hooks/guard-flow.py`, agents only | the call is blocked; only the owner can skip them |
| The checks of each changed part are green: format, lint, types, tests without a store; shared code compiles the rest | `ci.yaml` of each part, `tools/ci/parts.py` | red job |
| Tests that need Postgres or Kafka run when SQL, locks, migrations or money change | nothing: by hand ([ci.md](ci.md#tests-that-need-a-store)) | the fault reaches `dev`; e2e may miss it |
| Every third-party image has a digest and one version | `tools/ci/images.py check`, the first job of the CI | red run |
| The counts of units, scenarios and routed files do not fall | `tools/asdlc/floor.yaml`, read by `units.py`, `features.py` and `asdlc_config.py`; nothing: by hand | red job, when run; lower the floor only in the commit that deletes |
| A renamed, moved or deleted test changes its `VERIFIED BY` line in the same PR | `spec_proofs.py` (`repo`, by hand) | red job, when run |
| No secret in git | gitleaks on each checked part (`parts.py`); outside the parts: nothing, by hand (`security`); `test_no_literal_secret_in_committed_values` (g), by hand | red job; a secret outside every part reaches GitHub |
| No fixable HIGH or CRITICAL finding | nothing: by hand (trivy in `security`) | a vulnerable dependency ships |
| Heavy commands run through `tools/asdlc/wave/buildlock.sh` | the CI does it for its images; else nothing: discipline | the machine is overloaded and tests time out |

### Phase 6: Review

| Rule | Enforced by | When broken |
|---|---|---|
| Another agent than the author reviews, at most 3 rounds | `wave.js`; steps of `feature-run` | the lane stops and a human decides |
| Every `FEATURES.yaml` entry of the change passes | `feature-reviewer` | the change is not presented for a merge |
| A diff on `proto`, `auth` or `pii` paths gets its specialist reviewer | routing in `asdlc.config.yaml`: a script in `feature-run`, the review rules in a wave | a finding of that kind is missed |
| Auth, payment, PII and release paths need a human (`NEEDS_HUMAN`) | routing in `feature-run`; the merge by the owner | nothing stops it if the report leaves it out |

### Phase 7: Integrate

| Rule | Enforced by | When broken |
|---|---|---|
| A PR is a draft | `guard-flow.py`, agents only | the call is blocked |
| The PR names the results of the CI and the e2e | nothing: discipline | the owner decides without proof |
| Only the owner merges | `guard-flow.py` asks the owner before `gh pr merge`, agents only | unreviewed code on `main`; no environment changes yet |
| The full e2e is green on the integrated tree: before the PR in a wave, after the merge in an initiative | nothing: discipline (skills `wave-build`, `initiative-build`) | a promotion finds the fault later, and only in the scenarios of its services |
| A change is archived when every scenario is proven | `spec_sync.py --strict` (`specs`, by hand) | red job, when run |
| Nothing is pushed, merged or archived without the owner | nothing: discipline | the owner reverts it |

### Phase 8: Release

Commands and how to read a red promotion: [release.md](release.md).

| Rule | Enforced by | When broken |
|---|---|---|
| **CI.** A merge builds the changed services and runs their checks only when the tree was not green on the branch | `.gitea/workflows/ci.yaml`, `parts.py`, `pipeline.py ci`; `test_pipeline.py`, `test_ci_parts.py`, by hand | red run |
| A red context keeps its last green build and stops no other one | `pipeline.py` | the run is red, and a deploy of that context is refused |
| A merge releases `dev` by itself; `platform` and `staging` are `manual` | the `ci.yaml` files, `pipeline.py auto`; `pipeline.py check` refuses `auto` for `staging` | the run is red |
| **Dev.** A deploy takes only a green build of the commit | `deploy.py` | refused, nothing is written |
| The settings of Go services and the named Secrets are complete, no database is dirty, the stores are healthy | `deploy.py`, `required_settings.py`, `env-secrets.sh` | refused, nothing is written; a missing plain setting of `ai` shows only when its pod does not start |
| A changed setting needs a new release, also one that only `staging` uses: deploy `dev`, then promote | release files pin the settings (`configRevision`) | the old value stays, without a warning |
| A release is healthy when ArgoCD runs exactly this version | `deploy.py` | the last healthy release comes back and the run is red; a first release that is alone in its call stays `pending` |
| A release to `dev` is followed by the e2e of its services; a red one keeps the release | `deploy.py`, `release_e2e.py`; a rollback and `platform` run none | the run is red and names the scenarios; fix forward |
| The cluster changes only through `infra/gitops` and `deploy.py` | `guard-flow.py` blocks a changing `kubectl` in `agora-<env>`, agents only; ArgoCD reverts changes to its objects | the call is blocked; by hand, the change is gone or stays unknown |
| **Staging.** Off, except to prepare a deploy to production | nothing: discipline | the machine runs a second environment |
| Only what is healthy in `dev` is promoted, with the same commit and settings | `deploy.py` | refused |
| The contracts of direct calls fit between what moves and what stays | `compat.py` | refused; the message names the call to run |
| No other context there is `pending` | `deploy.py` | refused; name that context in the same call |
| The stores (`platform`) of `staging` are released alone | `deploy.py` | refused |
| They come from `main` | the form checks out `main`; the command on the laptop: nothing, discipline | stores that nobody merged run in `staging` |
| A promotion is healthy only after the e2e of its services over the public hosts, within 20 minutes | `release_e2e.py`; `test_release_e2e.py`, `test_deploy.py` | red scenarios run once more; still red: the last healthy releases come back |
| An unchanged release that is red stays `pending`; a first one is removed | `deploy.py` | other promotions wait until the `pending` one is green |
| A scenario that needed its second run gets its cause found | nothing: the log names it | flaky tests hide the next defect |
| Backend and app of one change are promoted in one call | nothing: discipline, unless a contract differs | new UI scenarios are red against the old app |
| `payment` alone runs with `ENV: test` and the mock provider in `staging` | `test_staging_is_strict_and_has_no_mock_data` (g), by hand | red job, when run |
| **Rollback.** It goes to the healthy release before the current one, keeps the newest migrations and runs no e2e | `deploy.py --rollback` | refused when only the SQL differs, or when the contracts do not fit |
| The rollback was tried once, and the drill is in the log | nothing: discipline ([rollback.md](../runbooks/rollback.md)) | the release gate is not met |
| The readiness questions are answered with file and line | nothing: discipline (skill `release`, step 1) | a new failure without alert, limit or runbook |

### Phase 9: Operate

| Rule | Enforced by | When broken |
|---|---|---|
| Somebody looks at the health of the environments: no alert fires in the cluster | nothing: discipline (`make -C infra/cluster status`) | a broken service is found by chance |
| `incident-triager` changes nothing and proposes one step | `guard-flow.py` | the call is blocked |
| A dirty database is repaired by the decision of the owner | `deploy.py` refuses every release and rollback of the context | see [failed-migration.md](../runbooks/failed-migration.md) |
| An environment with a `pending` release is not switched off | `deploy.py --running off` | refused |
| `cluster-down` keeps the data; `cluster-delete` loses it and is asked for first | `CONFIRM=marketplace` in `infra/cluster/Makefile` | refused without it |
| No `docker system prune` or `docker container prune` while the cluster is stopped | `guard-flow.py`, agents only; `cluster-down` prints a warning | the call is blocked; by hand, all data of both environments is lost |
| A full e2e on compose needs the cluster down; a promotion does not | `guard-flow.py`, agents only | the call is blocked; by hand, the machine runs out of memory |
| `~/.config/agora/tls` is kept | `ingress-cert.sh` stops when one file is missing | browsers refuse the hosts until they trust a new authority |

### Phase 10: Learn

| Rule | Enforced by | When broken |
|---|---|---|
| Every lesson of a wave has one outcome: check, rule, ADR or dropped with a reason | start condition of the next wave in `wave-build` | the next wave does not start |
| A defect that got past a check gets a test at the lowest level that catches it | nothing: discipline | it comes back |
| A lesson becomes a script when it can | nothing: discipline | one more rule that only discipline keeps |
| A change of `AGENTS.md`, an ADR, a checklist or a table above is approved by the owner | the merge | agents follow a rule that nobody approved |

## 3. Roles

The orchestrator is always the main session running a skill, because sub-agents cannot spawn
sub-agents. Each worker sees only what its role needs.

| Role | Sees | Cannot |
|---|---|---|
| Orchestrator (`initiative-plan`, `initiative-build`, `feature-run`, `spec-clarify`, `release`) | initiative, changes, worker results, verdict tables | write production code or tests |
| `team-spec-author` (1 per slice) | initiative, its owner unit, proto | write outside `openspec/changes/<slice>/` |
| `spec-quality-reviewer` | the spec | see code |
| `e2e-author` | spec + `FEATURES.yaml` | see service code |
| `test-author` | spec + interfaces/proto | see the implementation |
| `implementer` (own worktree) | tests + code | **edit tests** (blocked by `guard-tests.sh`) |
| `task-reviewer`, `feature-reviewer`, `privacy-reviewer` | diff, scenarios | edit anything |
| `incident-triager` | logs, metrics, `kubectl get/describe` | change anything; proposes one runbook step |
| `contract-boundary-reviewer`, `auth-scope-reviewer` | diff | — (routed by path glob, not by an LLM) |

## 4. Gates

Each gate runs **script → reviewer → human**, and the reviewer's table goes into the PR.

- **Scripts first.** Anything a machine can check is a script: path-glob routing, write-sets,
  secrets, `buf breaking`, spec format (`spec_lint.py`), self-mocks (`no_self_mock.py`), red-first.
- **A checklist, not a free-form review.** Each reviewer agent answers the questions in its own file, taken from
  published standards: ISO/IEC/IEEE 29148 and EARS (spec), 29119-4 and test-smell catalogs (task and feature),
  OWASP ASVS 4.0.3, Decree 13/2023 (privacy). Its verdict decides, and a blocking finding goes back to the author.
- **Risk goes to a human.** Script routing adds `NEEDS_HUMAN` for auth, payment, PII and prod release; a pass never clears it.

**Before a push** the CI checks the changed parts ([ci.md](ci.md)). The jobs below are those of `tools/asdlc/ci_local.sh`. They run by hand and guard nothing:

| Job | Checks | Fails the gate |
|---|---|---|
| `specs` | `openspec validate --strict`, `spec_lint`, scenario ↔ `FEATURES.yaml` cross-check on changed changes | yes |
| `features` | `features.py --strict`: manifests valid, every `covered_by` resolves, every scenario outside the operations suite has an owner entry, every app entry with `covered_by` names a backend besides `gateway` or sets `no_backend`, every line of `e2e/not-on-the-cluster.yaml` names a real scenario and a reason | yes |
| `repo` | `units.py --check` (unit map and count floor), `repo_doctor`, `pipeline.py check` (each `ci.yaml`, and no context uses code of another one), `spec_proofs`, `sql_check`, `validate_plan`, `asdlc_config --check`, manifest tests | yes |
| `proto` | `buf lint`, `buf breaking` vs base | yes |
| `tests-asdlc` | unit tests of the ASDLC, deploy, seed, e2e and observability scripts, of the forms, the guard hook and `red_first` | yes |
| `tdd` | red-first proof, `no_self_mock` | yes |
| `security` | gitleaks, Trivy (HIGH/CRITICAL), semgrep (advisory) | yes |
| `go`, `python`, `web` | the suites of the changed units of `units.yaml` | yes |
| `mutation` | mutation testing of the changed files; on request | never |
| `security-review` | Claude security review; on request | never |

## 5. Parallelism model

Parallel agents are only useful if they do not collide:

1. **Initiative → slices.** One slice is one OpenSpec change with an owner unit. `cross_change_check`
   proves the slices agree (every RPC/event used is provided by a contract slice, one owner per
   scenario, no two slices edit one requirement) and prints the build order.
2. **Contract serialization.** Contract slices (`contracts`) build first, sequentially; the
   rest build in waves with disjoint write-sets.
3. **Workspace isolation.** Each feature runs in its own git worktree and branch (`asdlc/<change>`).
4. **Track isolation.** Inside a change the e2e track and the code track are written by
   different agents from the same spec; the merged tree is the sync point.
5. **Runtime isolation.** One initiative at a time gets its own compose project
   (`tools/devenv/agora_env.py up <id>`): own infra, containers named `<id>-<unit>-1`, its own
   block of 100 host ports from 20000 up (10 envs at most), images `agora-<unit>:<id>` for the services it changes and the web apps. Main runs as project `agora`
   with `:local` images, rebuilt only after a merge (`promote`). Slice workers run unit tests and
   red-first only, no containers.
6. **Pre-merge preview.** `agora_env.py preview up <id>` deploys the initiative through ArgoCD
   to namespace `e2e-<id>` on kind; kind is not left running afterwards.
7. **Resource hygiene.** After a merge, `down <id>` and `preview down <id>` remove the env, its
   volumes and `:<id>` images; `dev-cleanup` removes merged worktrees and branches.

## 6. Definition of Done

A change is done when **all** of these hold.

**Spec**
- [ ] Locked by a human (`plans/<id>/LOCK.md`, `status: approved`) before build started.
- [ ] Every user-facing `#### Scenario:` maps 1:1 to a `FEATURES.yaml` acceptance line and a
      `.feature` scenario; a wrong requirement is fixed by a `MODIFIED` delta via `spec-clarify`.

**Tests**
- [ ] Minimum tests per scenario type ([`ASDLC-v2.md` §7](ASDLC-v2.md)): e2e + unit for
      behaviour, contract test + `buf breaking` for proto, an attack probe for permissions,
      property tests for invariants, a real broker for Kafka, a black-box job + leakage check for ML.
- [ ] Red-first proven; tests written by someone other than the implementer.
- [ ] Every e2e scenario has its `automated` entry, and `services` names the units whose behaviour it checks.
- [ ] E2E runs against the real stack through the public edge; known gaps are
      `xfail(strict=True)` with a reason; every flake is root-caused.

**Gates**
- [ ] Task gate per task, Feature gate per change, the CI green, the `ci_local.sh` jobs that the change can break run, every SKIP explained.
- [ ] `NEEDS_HUMAN` items signed off by a human.

**Release** (when shipped)
- [ ] The CI has a green build of the merge, `dev` is healthy with it and its e2e is green.
- [ ] Each scenario that needed a second run has a known cause. Before a deploy to production: promoted to `staging` and `healthy` there.
- [ ] The readiness questions are answered, and the rollback was drilled once.

## 7. Human in the loop

| Decision | Owner |
|---|---|
| Lock the spec; answers to `spec-clarify` | Human (the build refuses without `LOCK.md`) |
| Scope trade-offs, product behaviour | Human (the agent proposes options with a recommendation) |
| Merge, push, `openspec archive`, branch protection | Human, per action |
| Promotion to `staging`, rollback, switching an environment on or off | Human: presses the form or asks for the command. `dev` follows a merge by itself |
| Prod release | Human; there is no prod yet |
| Destructive operations (volumes, clusters, force pushes) | Human; reversible alternatives offered first |
| Rule changes from Learn (`AGENTS.md`, ADRs, reviewer checklists) | Human |
| Secrets | Never in git; dev defaults only where overridable |

## 8. Evidence: what the lifecycle caught

| Practice | Defect it surfaced |
|---|---|
| Root-causing flakes instead of retrying | Kafka consumers in two services **silently stopped** on a fetch timeout; notifications and order events stopped flowing |
| Probing authorization through the edge | **IDOR**: any signed-in user could book a payout from any seller's wallet to their own bank account |
| Turning a strict `xfail` green instead of keeping it | Seven broken links in the recommender path, from a warehouse on `/tmp` to wrong vector ids |
| Replacing mock-based pipeline tests with black-box job runs | Unevaluable runs were still promoted; gate decisions were not auditable |
| Auditing metrics, not just tests | **Data leakage** in offline evaluation: ndcg@10 went from 0.75 (leaky) to 0.08 (honest) |
| Live release drill (W4) | Smoke tests pointed at the wrong host; `gitops-push` silently skipped same-size files; a bad canary was auto-aborted in ~100 s |
| Red-first in the gate | Tests added after the code (green at base) are reported instead of counted as proof |

Baseline before v2 (from git history, `metrics/baseline.json`): median change cycle time 9.6 h,
p90 477 h. `metrics.py` reports against it.

## 9. Using the lifecycle

```bash
PY=e2e/.venv/bin/python

# 1-2  Initiative and specs (Claude Code skills); stops for the human lock
/initiative-plan <id>
openspec validate <slice> --strict
$PY tools/asdlc/spec_lint.py <slice>
$PY tools/asdlc/cross_change_check.py --slices plans/<id>/slices.yaml

# 4-6  Build after plans/<id>/LOCK.md is approved; one feature at a time: /feature-run <change>
/initiative-build <id>
tools/asdlc/red_first.sh --base origin/main
python3 tools/ci/push.py --github                 # CI of the changed parts, then the push
tools/asdlc/ci_local.sh specs features repo       # by hand (ci.md)
make -C e2e spec-check CHANGE=<change>

# Run the system the tests run against: the initiative's env, then the pre-merge preview
$PY tools/devenv/agora_env.py up <id> --slices plans/<id>/slices.yaml --src <worktree>
$PY tools/devenv/agora_env.py e2e <id> <feature files>
$PY tools/devenv/agora_env.py preview up <id> --slices plans/<id>/slices.yaml --src <worktree>
$PY tools/devenv/agora_env.py preview e2e <id>

# 7    After the human merges: main env, full suite, teardown, archive
$PY tools/devenv/agora_env.py promote
$PY tools/devenv/agora_env.py e2e main --all
$PY tools/devenv/agora_env.py down <id>; $PY tools/devenv/agora_env.py preview down <id>
openspec archive <change>

# 8    After the merge: the CI builds, releases dev and runs its e2e; staging only before production (forms: http://localhost:3030/ci/agora/actions)
make -C infra/cluster cluster-up
$PY tools/devenv/pipeline.py ci                   # by hand only when the workflow ci did not run
$PY tools/devenv/deploy.py dev <context>...       # by hand only for a manual context
$PY tools/devenv/deploy.py staging <context>...
$PY tools/devenv/deploy.py <env> <context> --rollback

# 9    Look at both environments; stop the cluster and keep its data
make -C infra/cluster status
make -C infra/cluster cluster-down
```

## 10. Known gaps

- **E2E does not guard a push.** It runs on `dev` after the merge, with the scenarios of the released services; a release of `edge` runs all that can run there. The full suite is `agora_env.py e2e`.
- **CI is light.** It starts no store, runs no tests of other parts after a change of shared code, and none of the checks of the whole repository. `main` can be broken until the next PR.
- **No checks** for `contexts/ai/finetune`.
- **Ten scenarios do not run on the cluster:** eight in `e2e/not-on-the-cluster.yaml`, one that needs `eval` and one that needs `modelserve`. They run
  only on compose.
- **No alert fires in the cluster**, because nothing deploys Prometheus there.
- **The rollback drill log is empty**, so the release gate is not met.
- **The limit of open changes is not checked.** 47 changes are open on 2026-12-26, the limit of the profile `solo` is 3.
- **`tdd` can be red for a known reason:** dependency bumps, and an e2e commit that comes after the first code commit.
- **`security --docker-tools` proves less in a git worktree:** the container does not see the main `.git` directory, so
  gitleaks scans 0 commits and still reports no leak. Check the line "commits scanned".

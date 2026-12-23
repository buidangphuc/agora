# Agora next: final plan for open findings, bounded contexts and shared frontend

Status: FINAL, 2026-12-22, written against `origin/main` `9d90e3998` (after PRs 146 and 147). Closed at the owner's request; section 8
uses the recommended option in every row, and the owner can change a row until its PR starts. No code has been changed.

This is the plan to follow. `plans/context-layout/plan.md` stays as the evidence for the context map, blast radius and
service decisions; where the two differ, this file wins (section 7).

## 1. Decision in short

1. Fix the open defects that touch money, orders and login first, each with a failing test.
2. Adopt bounded contexts as a **map plus an automatic check**, not as a directory move.
3. Refactor the 16 multi-step flows into named steps, after the defects in those flows are fixed.
4. Keep one copy of the proto contract.
5. Put the three web apps in one npm workspace **where they are**, then extract the proven duplicates.
6. Next round: name directories by context and use one Go module (track D). Merging services and a mobile app stay separate later decisions.

Order:

```
A: defects
B: context map -> 16 flows -> one proto -> error reasons
C: dead code -> session -> test tools -> REASSESS -> FE workspace -> FE packages -> STOP
D: tools read the map -> move directories -> one Go module -> service count (next round)
```

Each PR below merges alone and leaves `main` working. Sizes are S (one package), M (one
service or a migration) or L (several services or a contract change).

Evidence: findings were re-checked by reading current code; **no defect below has been reproduced yet**. The first step of
each fix is the red test. If that test cannot be made to fail, drop the item and record why.

## 2. What the architecture notes change

Source: the owner's vault, `System Design` and `Software Engineering/Architecture & Engineering Practices`. The notes were used as criteria, not copied; several describe a scale agora does not have.

| Note | Guidance | Effect here |
|---|---|---|
| Microservices Patterns | One service per bounded context, database per service; services that chat or always deploy together show a bad boundary | Contexts become the named boundary. A new cross-context call must be declared (B1). No shared database |
| Microservices Patterns | Too fine a service is fixed by merging, not by more infrastructure | `team-sharing` stays the only merge candidate. No mesh, no new gateway layer |
| Microservices Patterns | Shared domain libraries break contexts | No shared backend domain library, no frontend `domain` package. Shared code is contract, tokens, UI and technical helpers |
| Microservices Patterns | Saga steps must be idempotent and recoverable | Flash holds are recorded before they are committed (A3). Compensation keeps reading database rows (ADR-0007), not in-memory undo |
| Domain-Driven Design | Strategic design (language, boundaries, context map) is the high-value part; using DDD as a folder structure is cargo-culting | B1 delivers the map, the vocabulary and the relationship types. No directory move, no `entities/` or `valueobjects/` folders |
| Domain-Driven Design | A context is a solution boundary, a subdomain a business one; put the effort in the core | Section 3 marks each context core, supporting or generic. Track A and the flow refactor start with core |
| Service Granularity | Weigh reasons to split (scope, volatility, scaling, faults, security, growth) against reasons to keep together (transactions, workflow, shared domain code, data) and record the losing side | This list becomes the rule for a new service or a merge, written in an ADR |
| Architecture Quantum | Units that call each other synchronously share one availability | The five-context call cycle is one runtime unit today. See section 3 |
| Data Ownership Patterns | A table many services write gets one dedicated owner | `team-audit` stays separate. Its write stays synchronous because the rule is audit first, fail closed |
| Code Reuse Patterns | Copying suits only small, static code; share slow-changing technical code in small libraries | Proto copies go (B7); the shared frontend code is several small packages, not one |
| Payment Gateway Integration | The idempotency key belongs to a payment attempt that already exists | Persist the subscription id before charging (A1, A2) |
| Order Management | Transition matrix plus compare-and-set for each state change | Orders have this already; returns get the same table (B2) |
| Voucher Engine | Reserve, redeem, roll back, plus a worker that repairs stuck holds | Keep the lifecycle; add flash holds to the sweep (A3) and make preview free of side effects (A7) |
| Message Queue Reliability | Permanent errors go to the dead-letter queue, transient ones are retried | A8 and the GA4 item in section 5. A redrive tool already exists (`platform-core/packages/go-sdk/cmd/dlq-redrive`) |
| BFF and API Gateway | A BFF shapes data per client and holds no business rule; one BFF per client type | Next.js stays the web BFF. A mobile BFF is decided with the mobile product, not now |
| Rearchitecture vs v2; Migrations | Change in place; do not stack migrations; finish the last 20% | One mechanical migration at a time. Each PR deletes the mechanism it replaces |
| CI and Trunk-Based Development | Small batches; quarantine and fix flaky tests | 16 flows in five PRs instead of one; the flaky checkout sweep test is fixed in A3, before the refactor |

Deliberately **not** adopted: Redis Lua as the owner of voucher quota, order sharding, hot and cold order storage, cells,
service mesh, GraphQL, server-driven UI. The notes justify them for tens of thousands of requests per second or many teams.
Agora runs locally with one developer, and quota is already enforced in one Postgres transaction
(`team-promotion/internal/store/reservation.go`).

## 3. Bounded contexts

Ten contexts. A context is a language and a data boundary; it can hold more than one deployable.

| Context | Units | Subdomain (judgement) |
|---|---|---|
| Ordering | order | core |
| Catalog & Discovery | domain, search | core |
| Promotion & Growth | promotion, referral, sharing | core |
| AI | ai, eval, and the ML `platform-*` jobs except forecast | core |
| Payment | payment | supporting; money, so held to the core standard |
| Community | engagement | supporting |
| Messaging | chat, notification | supporting |
| Analytics | analytics, forecast | supporting |
| Identity & Trust | identity, verification | generic; verification is supporting |
| Audit | audit | generic |

Outside: `team-gateway` (edge), the three web apps (delivery), `platform-core`, `platform-gitops`, `platform-e2e`, `fe-platform`.

Three results decide the approach:

- All 27 synchronous caller-to-callee pairs cross a context boundary, so moving or merging inside a context removes no call.
- Identity, Catalog, Ordering, Payment and Promotion call each other in a cycle. A declared list of allowed calls stops it
  growing; reducing it needs a separate design. Until then these contexts share one availability: if one is down, flows that call it stop.
- No service merge is worth doing now. `team-sharing` into `team-referral` is the only candidate, and it saves 2 of 36 containers.

Rule to replace in `AGENTS.md` section 6: "a new table plus lifecycle means a new repo" becomes "split only for a named
reason (unrelated scope, volatility, scaling, faults, security, growth) that outweighs the reasons to keep together (one transaction, one
workflow, shared domain code, shared data); otherwise add a package to a service in the same context. Record the choice in an ADR".

## 4. The PRs

Three tracks. A = defects, B = backend structure, C = frontend. "Specs" names the OpenSpec specs a PR must change; a PR without that
line is not known to change specified behaviour.

### Step 0: clear the way (owner)

PRs 146 and 147 are merged and their worktrees and branches are removed. Remaining:

- Merge the housekeeping PR (`chore/prompt-audit`): the agent-doc corrections, three archived OpenSpec changes and this plan. B1 edits
  `AGENTS.md` too, so it starts after that.

### Track A: defects

**A1. Double charge when a seller retries the first plan (F1, S).** `team-promotion`
- Cause: the random subscription id is created in the transaction that rolls back, so a retry sends a new charge key and team-payment
  books a second fee.
- Change: insert the placeholder row in its own statement before the locked transaction, so the id survives.
- Red tests: `TestSubscribeRetryReplaysChargeKey` without its seed expects one fee; a Postgres test expects the same id after a failed lock.

**A2. Double charge when the seller switches plan after an error (M, only if decision 2 is yes).** `team-promotion`, one migration
- A1 does not cover this: the charge key contains the plan, so PRO then PREMIUM charges twice.
- Do not just remove the plan from the key. Renewal uses the same key, and a changed amount would lapse a seller who has already paid.
- Change: store the attempted plan and period on the row before charging; the next attempt resumes or refuses. Test both subscribe and renewal.
- Specs: `promotion-plan-billing`.

**A3. Holds at checkout (M).** `team-order`, one migration. One commit per item:
1. The flaky `TestExpiryConcurrentSweepsReleaseOnce`: find out whether the double release is a test or a product fault, then fix it.
2. H6: route `voucher_code` through the platform voucher slot. This removes the branch that also holds F3.
3. F2 at checkout: record flash hold ids before committing them, clear each after release, keep the saga PENDING until all are released.
4. F2 at cancel: the saga is already COMPLETED there, so the stale sweep never sees it. Add a durable "release owed" state that the sweep retries.
- Red tests: crash after the flash commit, then sweep; a release that fails during cancel, then sweep.
- Specs: `order-advertised-price`.

**A4. Shipping and returns (M).** `team-order`, one migration
- G12: shipping from the seller screen must create the shipment row. The tracking number is optional there, but the column is required and
  unique, so allow it to be empty and unique only when present. Never show an invented number (decision 4).
- G15: a partial refund must not reverse the whole order's sold count. Reverse it once refunded returns reach the goods value, without shipping.
- Specs: `seller-bulk-ship`, `order-listing-sales`.

**A5. Login survives a lost response (R1, then G19; M).** `team-identity`, its config and compose entry, proto comment, `platform-e2e`
- Today a lost refresh response logs the user out. On a repeat within the grace period, return the same successor token.
- Only hashes may be stored, so derive the successor: HMAC of the presented token with a server key, returned only if its hash equals the
  current one. This needs a new secret for `team-identity`, with a check in strict environments.
- Then keep used token hashes per session, so an older stolen token revokes the session. G19 alone would cause more false logouts.
- Two e2e scenarios change (the 11-second revoke and S19).
- Specs: `session-refresh`, `identity-auth-contract`, `frontend-session-continuity`.

**A6. What users see wrong today (M).** `team-notification`, three apps, `fe-platform`
- X3 and the date part of G27: one date helper with `Asia/Ho_Chi_Minh`. Times are 7 hours early in containers.
- X1: the seller "Đăng ký ngay" link goes to the buyer app's register page instead of a 404.
- X5: `frame-ancestors 'none'` for buyer and seller, buyer login accepts `next`, `safeNext` rejects control characters.
- Bug 12, if decision 7 is yes: log a thrown server action and show a generic error.

**A7. Voucher preview and edits (M).** `team-promotion`
- G8: preview validates without taking a hold, and a purge removes old released and expired rows, which hold buyer ids. F4: one UPDATE for voucher edits.
- The current spec and a test require a real hold here, so this reverses a written rule on purpose.
- Specs: `voucher-reservation-integrity`.

**A8. Failures that look like success (M).** `team-ai`, `team-eval`, `team-search`, `platform-recsys`, `platform-featurestore`
- D2 first: raw user ids reach the logs when Redis fails, which breaks a standing rule.
- Bug 9 and bug 10: unreadable events go to the dead-letter queue instead of being dropped or retried.
- D3, D4, D7, F5: a refused run keeps the serving data alive; a read error, an empty export and a cleanup error are reported as what they are.

### Track B: backend structure

**B1. Context map and check (S).** `platform-core/docs`, `scripts`, `AGENTS.md`, `CODEOWNERS`
- Add `CONTEXT_MAP.md`, a machine-readable `contexts.yaml` (unit to context, allowed synchronous calls) and an ADR.
- `scripts/repo_doctor.py` fails when a unit has no context or a service gets an undeclared upstream address.
- Replace the placeholder teams in `CODEOWNERS`, and keep its mapping of about 58 specs to services by moving it into `contexts.yaml`.
- Verify with a test that adds an undeclared call and expects a failure.

**B2 to B6. The 16 flows as named steps, one PR per service group.**

| PR | Flows |
|---|---|
| B2 `team-order` | `runCheckout`, checkout and preview guards, return transition table, `updateStatusTx` |
| B3 `team-payment` | `ApplyRefund`, `CreditSettlement` |
| B4 `team-verification`, `team-identity` | `SubmitWithDocuments`, `SetStatus` |
| B5 `team-eval` | erasure `Handle`, `CreateBatch`, analytics pull |
| B6 `team-search`, `team-gateway`, `team-analytics`, `platform-recsys` | `Execute`, `NewListingEventHandler`, `HandleTrack`, DuckDB `ensureSchema`, pipeline run |

- Before B2, land the characterization test on the old code (`~/.cache/agora-env/flow-pattern/zz_tape_test.go`), recording the whole call
  sequence for success and for a failure at each step.
- Rule: a list of steps where all steps share one failure rule; plain named calls where phases return different results or end early.
  The loop is about 8 lines, local to each package. A failure logs the saga or job id and the step name, never a raw user id.
- Behaviour must not change: same call order, errors and compensation. Startup code, login order, saga recovery sweeps and
  `CancelOrderWithReason` stay as they are.

**B7. One proto source (L).** Every consumer
- Generate from `platform-core/packages/proto`; delete the 222 copies, `sync-proto.sh` and the copy tests. Each unit keeps its own generated code.
- Closes X6: 21 copies already differ from the source.
- Specs: 17 specs require the copies to exist and match. Start with an OpenSpec change that replaces those rules with one "single source"
  rule, and update the notes in `FEATURES.yaml`. Keep the lint and breaking-change checks.
- Pilot `team-order` and `team-ai`. `team-ai` is the hard one: its image generates code from its own `proto/` folder, so it needs a
  compose `additional_contexts` entry, as `platform-finetune` already has.
- The full list of files to change is in `plans/context-layout/plan.md`, section 6, Phase 2.
- `go vet` passed for all 16 Go services against one shared module generated from the canonical proto. Tests, images, TypeScript and
  Python are not checked yet.
- Supersedes ADR-0001. `go-sdk` stays a tagged module (ADR-0018).

**B8. Error reasons end to end (H7 and bug 7, L).** `go-sdk` (new tag), `team-order`, three apps
- Add an optional reason to the SDK error rule and log the hidden cause. Use it for checkout and returns, then replace the message-text
  matching in the buyer app. Fallback errors become one Vietnamese message instead of backend English.
- Order inside: SDK change and tag, then the service, then the apps.

### Track C: frontend

**C1. Delete dead copies (M).** About 1,000 lines in seller, 700 in admin, 1,570 in buyer, counted by name, so confirm each with a
TypeScript-aware tool. Specs: those that name them, such as `ui-discovery`.

**C2. Buyer onto the shared `session` package (M).** Works with today's tarballs. Keep the cookie names so nobody is logged out. After A5.

**C3. One test toolchain (M).** Move the three apps to the vitest and jsdom versions `fe-platform` uses; mixing two vitest majors was the one
hard dependency conflict in the trial. Also settle a known clash: with nwsapi 2.2.27 an `fe-platform` Select test fails, and in the unseeded
lock, which has 2.2.28, a seller dashboard test fails. Gate: buyer 2,573, seller 1,424, admin 1,277, fe-platform 505, minus tests C1 removes.

**REASSESS before C4.** By now contexts are checked, the contract has one source and the dead code is gone. If the first task of C4 fails,
stop here: extraction still works through tarballs, with a re-vendor in each PR.

**C4. One workspace, in place (L).** No app directory moves.
- First task: repeat the build trial with today's directories. The trial that passed (install, type check, three builds, buyer and seller
  images) used `apps/` and `packages/` directories; in place, only lockfile resolution is proven.
- The root `package.json` lists the three apps, `fe-platform` and its packages and templates. `fe-platform` gives up its own lockfile,
  workspaces and dev dependencies and keeps its scripts. Check that one lockfile and one React version remain.
- Seed the lockfile from the buyer app; a fresh one moves 135 versions.
- Tailwind silently drops 53 selectors: fix the content paths and check that a class used only in `ui` reaches the app CSS.
- The React patch script silently patches nothing: resolve `next` properly and fail when no file is patched.
- Images: build from the repository root with an allow-list ignore file per Dockerfile that excludes `node_modules`, `.next` and local
  environment files. The root `.dockerignore` stays for recsys. The entry point inside the standalone output changes.
- Tools that assume one `node_modules` per app: `red_first.sh`, `gate_digest.py`, `agora_env.py` (stub generation, rebuild detection, preview
  build), the three app workflows and the mutation job in `asdlc-gates.yml`. Prove `red_first.sh` with one real TypeScript test before merging.
- Verify: C3 test counts minus the tarball tests, equal CSS size, three images, e2e smoke per app, one recsys image rebuild.
- Supersedes the delivery part of fe-platform ADR-0004 and ADR-0006. Service, image and container names stay.

**C5 to C8. Extract what is proven identical, one package per PR.**
- C5 config, checks and scripts.
- C6 `contract`: generated client for all services, plus the pure mappers buyer and seller share word for word.
- C7 server-only gateway helpers.
- C8 UI adapters.
- Server actions, screens and role-specific calls stay in the apps.

### STOP

The measured recurring costs are then gone. Run the full e2e suite and decide the later items from experience.

## 5. Later or parked

| Item | Why not now |
|---|---|
| Merge `team-sharing` into `team-referral` | Saves 2 containers; moves a table and a route. Done in D4 |
| Mobile app | No product decision. Contract, tokens, mappers and validation can be shared; screens are rewritten. 6 to 8% of buyer and seller code runs unchanged on React Native. First step would be a trial of login, refresh and one listing page |
| H8: one request id across the frontend, gateway and team-ai | Debugging value; do it after B8 |
| G9: a seller in debt can delete the account | Needs a contract field; do it after B7. Payout approval screen needs a product decision |
| G16 upload size limit, G17 re-index missing vectors, G21 bulk insert, G22 login throttling and KYC file swap, G28 GA4 trigger token and outage retry | Hardening. No money loss, and local volume does not trigger most of them |
| G3: kill switch reads "on" when Flipt is down | Needs an SDK tag; can join B8's tag if wanted |
| X2: missing upstream addresses in GitOps | Must be fixed before any cluster deploy; deployed environments are deferred by the owner |
| Bug 11: no screenshot from failed e2e steps | Small; do it with the next e2e change |
| `ListingForm.tsx`, `agora_env.py`, `shopping.py`, `llm_fake/server.py` still long | Split when next changed; `agora_env.py` is touched in C4 |
| AI and ML quality: B1, B2, B3, B4, B5, B6, C7, D1, D5, D6, Other-1 to Other-7 | Affects ranking, evaluation or developer tools, not orders. Make it one separate plan. Start with D5: the A/B dashboard always shows 0 latency and cost |
| Twelve OpenSpec changes of the Langfuse and eval work | `add-langfuse-llm-observability` must be archived first and has one open e2e task (7.3); the finished eval changes and `ai-safety-integrity` wait behind it. `eval-inline-guard`, `eval-buyer-feedback`, `eval-l1-synthetic`, `eval-dashboards`, `eval-admin-labeling-ui` and `eval-binary-judges` still have open tasks. Finish them with the AI and ML plan |
| Privacy: E3, E4, E5 | Needs a DPO decision on retention first |

Closed by an earlier owner decision; not reopened here: the model promotion gate (A1 to A7), judge failure policy (C1) and detect-only chat
guard (C5), anonymous ad clicks (G10), the settlement consumer starting at the end (part of G9), back-in-stock alerts only on a seller edit
(part of G27), the `useAsyncAction` error channel (bug 12), and the wider national-id pattern (X4).
Bug 12 deserves a second look (decision 7).

## 5a. Track D: directories by context (next round)

Approved by the owner on 2026-12-23 as the round after tracks A to C. It starts only after the owner has merged the three track PRs into
`main`, from a fresh `main`, with no other branch open. Goal: a directory name says what the code does, and a library bump happens in one place. It does not reduce coupling;
section 3 still holds.

Target:

```
apps/{buyer,seller,admin}            apps/mobile only with a mobile decision
contexts/
  ordering/order                     payment/payment
  catalog/{listing,search}           growth/{promotion,referral,sharing}
  identity/{identity,verification}   community/engagement
  messaging/{chat,notification}      audit/audit
  ai/{assistant,eval,recsys,modelserve,featurestore,finetune,langfuse}
  analytics/{warehouse,forecast}
edge/gateway
contracts/                           the proto source
packages/go/                         the SDK and shared Go tooling
packages/web/{contract,gateway-server,session,ui,tokens,config,checks}
infra/                               compose, gitops, deploy
e2e/  docs/  openspec/  tools/
```

Nothing runs in production and there is no real data (owner, 2026-12-23), so this track needs no compatibility layer:

- `team-*` disappears everywhere: directories, compose services, images, Kubernetes names, consumer groups, service names in logs and
  metrics, Go module paths. One name per unit, the same in all places. Topics are already named by domain and stay.
- Local databases, topics and volumes are recreated and reseeded instead of migrated. No old binary has to run beside a new one.
- What still holds: every gate and test, the audit-first rule, one database per service, and no real money movement.

**D1. Tools read units from the map (M).** `scripts`, `platform-e2e/scripts`, `scripts/devenv`, CI, `asdlc.config.yaml`
- `platform-core/docs/contexts.yaml` gains the path of every unit. Every tool that scans top-level directories or `team-*` reads it instead:
  the `*/FEATURES.yaml` globs, `repo_doctor.py`, `agora_env.py`, `red_first.sh`, `gate_digest.py`, the path rules for auth and payment
  risk, the workflow path filters and `CODEOWNERS`.
- Guard against a false green: fail when a unit in the map has no directory, a directory with a `FEATURES.yaml` is not in the map, or the
  number of manifests, scenarios or risk rules differs from before.
- No directory moves. Red test: a unit moved in a scratch tree is still found, and a missing one fails.

**D2. Move the directories (L, scripted).** One PR per step, no logic change in any of them:
1. `apps/` and `packages/web/` (about 2,700 path references).
2. `contexts/`, smallest first: audit, community, messaging, payment, ordering, identity, catalog, ai, growth, analytics (about 4,500).
3. `edge/`, `contracts/`, `packages/go/`, `infra/`, `e2e/`, `tools/`. Count these references first; they were not measured.
4. The remaining `team-*` names: compose services, images, Kubernetes names, consumer groups, service names, e2e container variables.
- The script reads old and new names from the map, uses `git mv`, and rewrites references. `openspec/changes/archive` and finished `plans/`
  stay as history; open OpenSpec changes are landed or rewritten first.
- Verify per PR: D1 counts equal, all gates, unit suites of the moved units, their image builds, e2e smoke. Full e2e once at the end.
- Rollback: revert that PR.

**D3. One Go module (L).** Supersedes ADR-0018 and part of ADR-0016
- One `go.mod` at the root replaces the 16 service modules and the SDK module. The SDK becomes an ordinary package: no tag, no bump PR.
- Service import paths change once, by script. Generated code becomes one shared package if D3 shows it builds; otherwise each service keeps its own.
- Boundary: a service must not import another service's packages. Go `internal/` directories enforce most of it, `repo_doctor.py` the rest.
- Costs to accept: every service uses the same library versions, and Docker builds need the root context with an allow-list per image.
- Pilot with `audit` and `order`, including both images and build times, and stop if images grow or builds slow down noticeably.
- Needs all services on compatible versions; they already share Go 1.26 and the main libraries.

**D4. Merge `sharing` into `referral` (M).** With no data to keep, the move costs one migration file and one route. It fails the split test of ADR-0020:
no scope, scaling, fault or security reason of its own. The sharing RPC package stays, so clients do not change. No other merge: money, audit and KYC
keep their boundaries.

**D5. Squash the migrations (S per service).** One initial schema per service replaces the history, checked by comparing the resulting schema with the old one.
Last chance to do this cheaply is before the first production deploy.

**D6. A Kafka outage must not stop a service (M).** Found by the e2e run of 2026-12-23; the behaviour is older than this plan
- `pkg/consume` returns a failed offset commit as a fatal error, so a broker outage at that moment drains and exits the whole service, its
  gRPC API included. `team-payment` and `team-verification` both exited this way. Compose now restarts them (`restart: on-failure:5`), as Kubernetes does.
- Fix: keep the uncommitted offsets, log, and retry with backoff until the broker answers or the context ends; readiness reports the outage.
  Red test: stop the broker between handling and commit, expect the service to stay up and the offset to be committed after the broker returns.
- After D3, so that one change reaches every service without a tag.

Order: D1, D4, D2, D3, D6, D5. D4 goes before the move so there is one unit less to move. D3 can be dropped without losing the rest.

## 6. How each PR is run

- One worktree per PR as a sibling of the repo, one PR open at a time. Builds and tests run one after another; the machine is weak.
- Defects: red test, fix, green. Refactors: characterization test first, no behaviour change.
- Before each push: the `pre-commit-ci` checks, `docs-sync`, and the tests of every touched unit. PRs open as drafts; the owner merges.
- E2e: the groups of the touched flow for track A, B2 to B6 and B8; smoke for each app for B7 and C1 to C8; one full run at STOP.
- Rollback is `git revert`. A2, A3, A4 and A5 have additive or relaxing migrations: revert the code and leave the schema.
- Required order: A1 before A2; A3 and A4 before B2; A5 before C2; B7 before C4 and C6; C3 before C4; C4 before C5 to C8 unless the
  reassess step chooses tarballs. Everything else can be reordered.
- Default order: A1, A3, A4, A5, A6, A7, A8, B1, B2 to B6, B7, B8, C1 to C8. A2 follows A1 if approved.

## 7. Corrections to `plans/context-layout/plan.md`

- Phase 0 there is done once the housekeeping PR merges.
- The workspace trial is finished: feasible, with the conditions in C3 and C4.
- The layout numbers were checked by a second reviewer and hold with small differences (34 instead of 35 proto-sync changes; 13 instead
  of 14 wide changes left after removing generated files).
- The 16-flow refactor goes after the defects and before the proto and frontend work.

## 8. Decisions

| # | Question | Chosen |
|---|---|---|
| 1 | Approve the order, the reassess step before C4 and the STOP point? | Yes |
| 2 | Also prevent a second charge when the seller switches plan after an error (A2)? | Yes. It costs a migration and a spec change |
| 3 | Refresh grace period | 60 seconds instead of 10. More forgiving, but a stolen token stays usable longer |
| 4 | Shipping without a tracking number | Allow it, never invent one. Leave already shipped orders as they are |
| 5 | Ten contexts and the new rule for creating a service? | Yes |
| 6 | Flow refactor: local step loop, log the failed step, one PR per service group? | Yes |
| 7 | Reopen bug 12 with the small fix only? It was closed earlier; today a thrown server action shows the user nothing | Yes, inside A6 |
| 8 | Frontend workspace in place, without moving app directories? | Yes |
| 9 | Directories by context and one Go module as the next round (track D)? | Yes, decided 2026-12-23 |

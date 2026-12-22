# Bounded contexts and one frontend workspace: migration plan

Superseded for order and scope by `plans/agora-next/plan.md`; this file stays as evidence for the context map and blast radius.

Status: PROPOSAL, nothing approved, no code changed. Written 2026-12-22 against `origin/main` 26aa5db6a.

**Recommendation.** Adopt bounded contexts first as a checked map and rule (phase 1), then remove the
polyrepo mechanics that cost work: proto copies (phase 2) and frontend tarballs (phase 3). Stop and
reassess there. Move directories (phase 5) only if navigation still hurts. Merge no service now.

Why not start with the directories: no synchronous call between services stays inside any proposed
context (section 1.3), so grouping directories changes navigation, not coupling.

## Evidence labels

- **[M]** measured here by a command, or read at the cited `path:line`.
- **[R]** measured by the parallel review and confirmed by its verifier.
- **[r]** reported by the layout review, verifier not finished when this was written.
- **[J]** judgement.
- **PENDING** waits for the FE workspace spike or a verifier. Do not build on it yet.

## 1. Context map

### 1.1 Contexts

Data ownership comes from `CREATE TABLE` in each unit's migrations and `DATABASE_URL` in
`docker-compose.services.yaml:67-675` [M]. Contexts are a judgement drawn from the edges in 1.2 and 1.3.

| Context | Units today | Data owned | Deployables |
|---|---|---|---|
| Identity & Trust | `team-identity`, `team-verification` | `identity_db`: users, sessions, consents, user_addresses, login_history, handoff codes. `verification_db`: kyc_submissions, kyc_documents, kyc_upload_grants, plus an encrypted KYC bucket | 2 |
| Catalog & Discovery | `team-domain`, `team-search` | `listing_db`: listings, variants, categories, storefronts, bundles, stock reservations. `search_db`: saved_searches, plus the OpenSearch read model | 2 + indexer |
| Ordering | `team-order` | `order_db`: carts, orders, sagas, shipments, returns, listing_sales | 1 |
| Payment | `team-payment` | `payment_db`: transactions, refunds, wallets, wallet_ledger, payout_requests | 1 |
| Promotion & Growth | `team-promotion`, `team-referral`, `team-sharing` | `promotion_db`: vouchers, flash sales, ad campaigns, seller subscriptions. `referral_db`: codes, referrals, rewards. `sharing_db`: share_links | 3 |
| Community | `team-engagement` | `engagement_db`: reviews, Q&A, favorites, follows, collections, view_history, disputes, reports, loyalty_accounts, checkins | 1 |
| Messaging | `team-chat`, `team-notification` | `chat_db`: threads, messages, quick_replies. `notification_db`: notifications, prefs, alert_subscriptions | 2 |
| AI | `team-ai`, `team-eval`; `platform-modelserve`, `-langfuse`, `-finetune`, `-recsys`, `-featurestore` | `eval_db`: labeling, judge scores, trace snapshots. Qdrant collections and Redis features | 2 + platform jobs |
| Analytics | `team-analytics`; `platform-forecast` | Warehouse, Parquet exports, forecasts in Redis DB 3 | 1 + GA4 relay + job |
| Audit | `team-audit` | `audit_db`: audit_events | 1 |

Not contexts: `team-gateway` (edge), the three `team-frontend*` apps (delivery), `platform-core`,
`platform-gitops`, `platform-e2e`, `fe-platform` (shared tooling and contract).

### 1.2 Events between units [M]

Read from the event-type constants in each unit's `internal/events`, `internal/consumer`,
`internal/settlement`, `internal/revocation` or Python decoder.

| Topic | Producer | Consumers (events acted on) |
|---|---|---|
| `listing.events` | domain (`ListingChanged`, `ListingStockChanged`) | search, engagement, notification, analytics; `team-ai` has an indexer (`team-ai/app/modules/messaging/listing_indexer/decode.py:13`) |
| `order.events` | order (8 lifecycle types plus `ListingSalesChanged`, `team-order/internal/events/publisher.go:24-45`, `listing_sales.go:18`) | payment (paid, cancelled, return refunded), notification (8), referral (completed, return requested), search (sales), analytics and GA4 relay (paid) |
| `payment.events` | payment (`PaymentSettled`) | order |
| `engagement.events` | engagement | order (`DisputeResolved`), search (`ListingRatingChanged`), analytics (6 types) |
| `referral.events` | referral | promotion (`ReferralAttributed`, `ReferralRejected`) |
| `chat.events` | chat (`ChatMessage`) | notification |
| `identity.events` | identity | `UserErased`: 14 `team-*` units plus recsys. `UserRegistered`: promotion, referral. `UserStatusChanged`: domain. `SessionRevoked`: gateway |
| `analytics.events` | gateway (`TrackingEvent`) | analytics, GA4 relay, recsys nearline |
| `promotion.events` | promotion (`VoucherChanged`, `FlashSaleChanged`) | no consumer found |

Events with one side missing in non-test code [M]: `UserRoleGranted` has no consumer.
`ReferralRewardReleased` has none either, which is documented (`openspec/specs/new-user-vouchers/spec.md:63` [R]).
Search handles `ListingBaseInfoChanged` and `ListingPricingChanged`, and search plus engagement handle
`ListingStatusChanged`, but no producer of these three was found. Record them in the map; fixing them is out of scope.

### 1.3 Synchronous calls between units [M]

| Caller | Callee and use | Where |
|---|---|---|
| order | domain (listing, bundle, stock), identity (address), promotion (voucher and flash holds), audit | `team-order/internal/upstream/domain.go:59-62`, `internal/app/app.go:120` |
| promotion | domain `GetListing`, order `HasCompletedOrder`, payment `ChargeSellerFee`, audit | `team-promotion/internal/upstream/{domain,order,payment,audit}.go` |
| domain | promotion `GetEntitlements`, ai `ScreenListing`, audit | `team-domain/internal/listing/entitlements.go:37`, `internal/screen/ai.go:47`, `internal/app/app.go:118` |
| payment | order `GetOrder`, verification `GetVerificationStatus`, audit | `team-payment/internal/payment/service.go:154`, `internal/upstream/{verification,audit}.go` |
| identity | order and payment obligations, audit | `team-identity/internal/upstream/obligations.go:37,45`, `audit.go:21` |
| engagement | order `GetOrder` and `GetReturnRequest`, audit | `team-engagement/internal/upstream/order.go:56,113`, `audit.go:18` |
| notification | domain (storefront names), identity (profile names) | `team-notification/internal/names/names.go:69,82` |
| chat | domain `GetListing` | `team-chat/internal/upstream/domain.go:38` |
| verification | audit | `team-verification/internal/upstream/audit.go:18` |
| search indexer | ai `ClassifyTags` | `team-search/internal/taxonomy/classifier.go:78` |
| eval | identity `GetUserConsent` | `team-eval/internal/identity/consent.go:35` |
| ai | domain `GetListing`, search | `team-ai/app/modules/business/ai_assistant/adapters/{listing,search}.py` |

That is 27 caller-to-callee pairs, and all 27 cross a context boundary. Two results follow:

1. No merge inside a context removes a synchronous call.
2. Identity, Catalog, Ordering, Payment and Promotion form one call cycle [R]. Directories cannot fix it.
   The 16-flow proposal or a later ADR would have to.

### 1.4 Relationships [J]

| Upstream | Downstream | Type |
|---|---|---|
| Identity | all | Published language (`identity.events`) and open host service. Identity also depends on Ordering and Payment for its obligations check, so the pair is mutual |
| Catalog | Ordering | Customer/supplier: Ordering drives stock reserve, commit and release |
| Promotion | Ordering | Partnership: holds are interleaved with the checkout saga, and Promotion calls back |
| Ordering | Payment | Partnership through events in both directions; Payment also reads orders |
| Promotion | Catalog | Customer/supplier for entitlements, and Promotion reads listings back (mutual) |
| Payment | Promotion | Customer/supplier for seller fees |
| Identity & Trust (KYC) | Payment | Customer/supplier: payout gate |
| Ordering, Community | Catalog (search) | Conformist read model fed by events |
| Catalog, Ordering | Messaging | Conformist consumer |
| Ordering | Community | Customer/supplier; `DisputeResolved` flows back |
| AI | Catalog | Customer/supplier for screening and tags; the assistant reads Catalog back |
| Audit | seven writers | Open host service, fail closed (`AGENTS.md` section 3, rule 6) |
| all | Analytics | Conformist consumer |

### 1.5 Changes to the draft map

| Draft | Verdict |
|---|---|
| Catalog & Discovery; Ordering; Payment; Audit | Keep. Catalog's grouping rests on `listing.events` |
| Promotion & Growth | Keep. `referral.events` is read only by promotion. Sharing has no link to either in the backend; it stays because its links carry UTM data and serve referral invites (`team-frontend/src/features/account/referral/actions.ts:25`) |
| Engagement & Messaging | **Split.** No call or event connects engagement with chat or notification |
| AI & Data | **Split.** Analytics serves sales and seller data and has no call to or from `team-ai` or `team-eval` |
| Identity & Trust | Keep, weak evidence. Verification has no direct call to or from identity and shares only `identity.events`. The grouping is by language |

`team-engagement` is the least cohesive unit [J]: disputes lean to Ordering, and loyalty and check-ins to
Growth. `team-promotion` also holds seller monetisation (`internal/subscription`, `internal/sponsored`).
`chat.proto` carries both buyer-seller chat and AI token streaming, which the gateway routes to `team-ai`
(`team-gateway/internal/upstream/clients.go:192-194`). Note these in the map; do not split them in this plan.

## 2. Target layout

If phase 5 is approved. Phases 1 to 4 need no backend directory move.

```
contexts/
  identity-trust/{identity,verification}
  catalog/{domain,search}
  ordering/order
  payment/payment
  growth/{promotion,referral,sharing}
  community/engagement
  messaging/{chat,notification}
  ai/{ai,eval}
  analytics/analytics
  audit/audit
edge/gateway
frontend/
  apps/{buyer,seller,admin}        apps/mobile only once a mobile product is decided
  packages/{tokens,ui,session,contract,gateway-server,checks,config}
platform-core/  platform-e2e/  platform-gitops/  platform-*/     unchanged
```

- Deploy identity does not change: compose services, images, Kubernetes names, databases, topics and consumer
  groups keep `team-*`. Consumer groups such as `team-order.payment` hold committed offsets
  (`docker-compose.services.yaml:399`), so renaming them is a stateful migration.
- Go module paths (`github.com/buidangphuc/team-*`) stay, because 1,138 Go files import them [M].
- ML `platform-*` directories appear in the map but do not move. They have their own CI path filters
  (`.github/workflows/services-ci.yml:8`), and moving them brings no measured gain.

## 3. Deployables: keep or merge

Compose has 22 long-running `team-*` containers and 14 migrate jobs [R]. One merge saves 2 of 36.
Runtime memory was not measured.

| Service | LOC / RPCs / tables [R] | Decision | Evidence, gain, cost |
|---|---|---|---|
| audit | 481 / 2 / 1 | **Keep** | Seven services write to it before admin mutations, fail closed. A merge ties the other six to one writer's uptime and weakens isolation of the trail. Gain: 2 containers |
| verification | 2,031 / 7 / 3 | **Keep** | Holds KYC storage credentials and a retention sweeper. A merge puts them inside login or money. Its only caller is the payout gate |
| payment | 4,567 / 14 / 7 | **Keep** | Ledger and payouts. Settlement with order already runs on events, and order has no payment client |
| sharing | 582 / 2 / 1 | **Keep for now, optional merge** | No security, scaling or failure reason to stand alone, but no narrow change ever touched it [R], so a merge saves little recurring work. If wanted, merge into **referral**: same context, and referral already consumes `UserErased`. The review first proposed engagement; its verifier called that a domain mismatch. Cost: move one table, keep `platform.sharing.v1`, repoint `UPSTREAM_SHARING_ADDR`, keep anonymous access limited to the sharing RPCs |
| referral | 1,911 / 4 / 7 | **Keep** | Merging into promotion removes one topic hop but moves 7 tables and 3 consumers into a 7,163-LOC service. Decide first who credits released xu: `loyalty_accounts` is in engagement |
| chat | 1,234 / 8 / 4 | **Keep** | A merge with notification could drop `chat.events` and an outbox, but joins two migration histories. Real-time chat would argue for separate scaling |
| notification | 1,574 / 8 / 6 | **Keep** | Same pair. It serves three producers, not only chat |

The larger units also stay. Merging order with promotion is the only option that removes distributed steps,
yet stock stays in domain, so the saga remains; it would create a 17k-LOC money service.

**Rule to change:** `AGENTS.md` section 6 says a new table plus lifecycle means a new repo. That rule produces
services like sharing. Proposed: *a new service needs its own security, scaling or failure reason; otherwise add
a package to a service in the same context.*

## 4. Shared mechanics and ADRs

### 4.1 Proto

Today: 222 copies in 20 units, 21 of them different from the source, and no `proto/v*` tag although
ADR-0001 requires one [M]. Copies appear in 35 of 176 first-parent changes [r].

Target: `platform-core/packages/proto` is the only copy. Each unit keeps its own gitignored generated code and
import prefix; only the `buf` input changes:

```yaml
inputs:
  - directory: ../platform-core/packages/proto
    paths: [../platform-core/packages/proto/platform/<package>/v1, ...]
```

Checked in a scratch directory with buf 1.72.0 and a no-op local plugin: an input outside the module directory
works, with and without `paths` [M]. **Not tested:** compiling the services against the current contract.

Rejected for now [J]: one shared generated Go package. It rewrites 1,127 import lines in 635 files and forces
wider Docker contexts, for no further reduction in contract drift.

### 4.2 go-sdk

Keep the tagged module (ADR-0018). The SDK tree at tag `v1.1.1` equals `HEAD`, and all 16 services require
v1.1.1 [M], so there is no drift to fix. Alternatives, tried on toy modules with Go 1.27.1 [M]:

- `go.work` builds against the local SDK, but `go mod tidy` ignores the workspace and still fetches the tag.
  A build also fails if any module listed in `go.work` is missing, so images would need every service.
- `replace` handles build and tidy, but layout guard tests in 14 services forbid it (for example
  `team-order/internal/app/layout_test.go:79`), and image contexts would have to widen.

Revisit if SDK releases become frequent: 5 releases carry the current tag path [M].

### 4.3 Frontend tarballs

Today: 15 committed `.tgz` files, 5 packages in 3 apps [M]. Their only stated reason is that an image "builds from
its own directory only" (`fe-platform/docs/ADR/0006-three-apps-on-the-platform.md:17`). Target: one npm
workspace, one lockfile, and images built from the repo root.

### 4.4 ADR changes

| ADR | Effect |
|---|---|
| platform-core 0001 | **Superseded** in phase 2. Its premise (separate clones) is false: this is one repository |
| platform-core 0016 | Layout rules stay. Its distribution part is already superseded by 0018. Amend the "single repo clone builds without the others" consequence (line 176) |
| platform-core 0018 | **Unchanged.** Relative paths to `go-service.mk` and the lint config change only in phase 5 |
| fe-platform 0004 | **Superseded** in phase 3 (registry, Changesets). "Ship source" can stay |
| fe-platform 0005 | **Unchanged**: native shares tokens and contract, not components. Extend it only when a mobile app starts |
| fe-platform 0006 | **Superseded in part**: only package delivery (lines 9 and 17). Three apps, hosts and separate sessions stay |
| fe-platform 0008 | Amend: checks come from the workspace instead of `vendor/` |

New: one platform ADR for contexts and the service rule (phase 1), one for proto (phase 2), one frontend ADR (phase 3).

## 5. Frontend workspace and mobile

### 5.1 Packages

| Package | Content | Reusable on mobile |
|---|---|---|
| `tokens` | exists; `tokens.json` is the platform-neutral output | yes |
| `contract` | generated TypeScript for all services, errors, a client factory that takes the transport | yes |
| `gateway-server` | server-only Next code: token forwarding, `connect-node`. 47 identical buyer/seller declarations, 670 LOC [R] | no |
| view types and mappers | 74 identical buyer/seller declarations, 674 LOC [R]. Start inside `contract` as a pure entry point | yes |
| `session` | exists; move the buyer app onto it, keeping its cookie names | only token expiry logic |
| `ui` | exists; absorb the copied adapters: 1,582 prod and 2,716 test LOC, gross [R] | no, DOM only |
| `checks`, `config` | boundary rules, Tailwind, Next config, React patches | no |

- For orders, payment and listings, every same-named buyer and seller declaration is identical [R].
  Extraction there is a low-risk move, not a reconciliation.
- Do not create a broad `domain` package: buyer and seller share only 40 LOC in `*/domain` [R].
- `@fe-platform/api-client` cannot serve as `contract` as it is. It wires 9 services, no app source uses it, and
  it imports `server-only` (`fe-platform/packages/api-client/src/client.ts:1`).
- Delete dead copies before extracting: about 1,000 LOC in seller, 700 in admin, 1,570 in buyer (name matching, so confirm
  with a TypeScript-aware tool) [R]. Some are required by live specs, such as `openspec/specs/ui-discovery/spec.md:137-155`,
  so deletion needs an OpenSpec change. Dead, identical and drifted counts overlap; do not add them.
- Since the split, 81 of 416 app commits wrote the same path in more than one app: 116 package or lock files, 78 proto,
  61 code, 39 docs [R]. Phase 2 removes the proto part, phase 3 the packaging part, and only phase 4 the code part.

### 5.2 What a mobile app gets

An upper bound of 6.4% of buyer code and 8.1% of seller code runs on React Native unchanged; about 68% and 59%
is DOM rendering [R]. Mobile can share contract, tokens, mappers, labels and validation. **Screens are written
again.** The workspace is justified by the three web apps; mobile is a bonus.

If a store app is wanted, Expo fits best and Capacitor poorly, because these apps rely on server rendering [R].
Prove login, refresh and one listing page on a simulator before committing. Nothing has run on a device.

### 5.3 Backend work for a native client

Login, refresh, session listing and revocation already work with bearer tokens in the response body [R].

| Work | When |
|---|---|
| Make refresh safe to retry. A lost response after rotation revokes the session once the 10 s grace passes (`team-identity/internal/identity/refresh.go:32`, `internal/store/session.go:317-320`). By code reading web is exposed too; reproduce it with a test first | Now, separate from this plan |
| Typed error reasons instead of matching message text; password reset plus a delivery channel | Helps web too |
| Device registration, push sender, link targets that are not web paths | Only with a mobile decision |
| Real-time buyer-seller chat. None exists: `StreamChat` is AI only and the gateway's SSE broker has no producer | Only with a mobile decision |
| Tracking consent for native (the gateway trusts only the cookie, on purpose), limits for shared carrier IPs | Only with a mobile decision |

## 6. Phases

Each phase is its own PR or PR series, merges alone, and rolls back with `git revert`. None changes a database,
topic, consumer group or deploy name, so no rollback needs a data step.

Common gate, called GATE below:

```bash
scripts/asdlc/ci_local.sh specs features repo proto tests-asdlc
```

### Phase 0: clear the way

1. Land or close draft PR 146: 104 files across 11 units [M].
2. Land `fix/security-scan`: 20 files, mostly `platform-*` and `openspec` [M].
3. Commit the uncommitted edits in `.claude/`, `AGENTS.md`, `docs/` and `platform-e2e/AGENTS.md`. Phase 1 edits `AGENTS.md`.
4. The possible double charge in `team-promotion`, if approved, goes before everything here because it concerns money.
   The 16-flow refactor can run beside phases 1 to 4 but must land before phase 5.

### Phase 1: contexts as a map and a rule (cheap first phase)

- Add `platform-core/docs/CONTEXT_MAP.md` from section 1, and a machine-readable `contexts.yaml`: unit to context,
  and allowed synchronous edges.
- Extend `scripts/repo_doctor.py` to fail when a unit has no context, or when an `UPSTREAM_*_ADDR` in compose is not an
  allowed edge. The Python calls from `team-ai` need their own entry.
- Update `AGENTS.md` ("polyrepo" wording, and the service rule from section 3 of this plan) and delete or shrink `CODEOWNERS`, whose teams are
  declared placeholders on line 1.
- Blast radius: about 5 files, no runtime change.
- Verify: GATE, plus a `repo_doctor` test that adds an undeclared edge and expects a failure.
- Rollback: revert.

This delivers what bounded contexts are for: a named boundary, and a new cross-context call becomes a visible decision.

### Phase 2: one proto source

- Change the 24 `directory: proto` inputs, delete the 222 copies and the stale `platform-core/tools/sync-proto.sh`.
- `team-ai` differs: `scripts/gen_proto.py` reads `team-ai/proto`, and its image generates stubs from that folder
  (`team-ai/Dockerfile:35-37`). Use a compose `additional_contexts` entry, as `platform-finetune` already does.
- Repoint 6 e2e support files that read `team-*/proto`, for example `platform-e2e/tests/e2e/step_definitions/order_q7_steps.py:34`.
- Delete or rewrite the consumer-copy guards in `platform-core/packages/proto`: 10 `*consumer_copies_test.sh` scripts,
  the copy checks in `pah_contract_test.sh` and 2 Go tests.
- Update `red_first.sh:274`, the `proto-change`, `docs-sync` and `repo-doctor` skills, and the FE CI codegen step.
- Risk: 21 stale copies move to the current contract at once. Changes should be additive, but this is untested. Pilot
  `team-domain` (4 stale files) and `team-order` (2) before the rest.
- Verify: per unit, generate then `go vet ./... && go test ./...`, the FE `npm run check`, or the `team-ai` pytest suite;
  build the `team-ai` image; GATE; then the e2e smoke set in a feature env. `git ls-files 'team-*' | grep -c '\.proto$'`
  must print 0.
- Run builds one at a time; the machine is weak. Duration was not measured.
- Rollback: revert restores copies and inputs together.

### Phase 3: one frontend workspace, in place

- Add a root `package.json` whose workspaces are `fe-platform/packages/*`, `fe-platform/templates/*` and the three app
  directories. One lockfile. **No app directory moves**, which avoids rewriting 2,734 path references.
- Delete `vendor/`, `vendor.mjs` and `vendor:check`. Switch the three images and CI workflows to the root context with
  per-Dockerfile ignore files. The root `.dockerignore` allow-lists only recsys inputs, so FE images need their own.
- Teach `scripts/devenv/agora_env.py` shared inputs: `changed_builders` rebuilds by build directory, so a change in a shared
  package would leave app images stale. `gen_stubs` also runs `npm ci` inside each app.
- Known traps: `scripts/patch-react-dom-ping.mjs` patches the app's own `node_modules/next` and skips missing files, so with
  a hoisted `next` it would silently patch nothing [R]. `tailwind.config.ts:101-102` hard-codes `./node_modules/@fe-platform`.
  No app sets `outputFileTracingRoot`, and the images run `server.js` from the standalone root.
- **PENDING on the spike:** hoisting (`fe-platform` has vitest 5, the apps vitest 2), standalone output from a workspace, and
  image size.
- **This phase is a convenience, not a prerequisite** [R]. Phase 4 also works through today's tarballs, at the price of a
  re-vendor in every package PR. Workspace first is the better order only if the spike is clean [J]. If it is not, skip to phase 4.
- Blast radius: 3 apps, 4 workflows, 3 compose build blocks, `agora_env.py`, `gate_digest.py:248` (reads
  `team-frontend/node_modules`), `docs/agents/project.md` and 3 ADRs.
- Verify: `npm ci` once, then `npm run check` and `npm run build` per app, three image builds, buyer, seller and admin e2e smoke,
  and GATE. `git ls-files '*.tgz' | wc -l` must print 0.
- Rollback: revert restores tarballs and lockfiles.

### Phase 4: extract the proven duplicates

One PR per package: delete dead copies, `config` and `checks`, buyer onto `session`, `contract` with mappers,
`gateway-server`, `ui` adapters. Keep server actions, screens and role-specific calls in the apps.

- Verify: per app `npm run check` and `npm run build`; for `session`, a test that existing buyer cookies still work, plus the auth e2e.
- Rollback: revert the one package PR.

### STOP POINT

The measured recurring costs in this plan are handled: copies, contract drift, tarballs and proven duplicates. Context
boundaries are named and checked. Continue only if finding code by directory is still a real annoyance.

### Phase 5 (optional): move directories by context

Scripted from `contexts.yaml`, one context per PR, smallest first. Path-style references (`team-x/`) outside each unit's own
code, including `FEATURES.yaml` files and excluding `plans/` and `openspec/changes/` [M]:

| Move | References | Move | References |
|---|---|---|---|
| audit | 86 | catalog | 654 |
| community | 148 | ai | 710 |
| messaging | 301 | growth | 804 |
| payment | 316 | gateway | 404 |
| ordering | 429 | analytics | 474 |
| identity-trust | 554 | frontend (3 apps) | 2,734 |

By area, all units together:

| Area | Path references `team-*/` | Any `team-*` name (mostly unchanged) |
|---|---|---|
| `openspec/specs` | 3,290 | 7,213 |
| `platform-core` | 81 | 785 |
| `platform-gitops` | 54 | 880 |
| `scripts` | 32 | 317 |
| `.github` | 28 | 69 |
| `docs` | 19 | 361 |
| `platform-e2e` | 17 | 1,001 |
| `.claude` | 5 | 30 |
| compose | 20 distinct build contexts | 265 |

Leave `openspec/changes/archive` and `plans/` as history. 14 OpenSpec changes are still active; land or rewrite those that
name a moved path.

**Main risk: false green.** Tools assume a flat layout and would silently skip moved units:

- `*/FEATURES.yaml` globs: `platform-e2e/scripts/features.py:55`, `spec_sync.py:71,83,164,197`, `scripts/asdlc/cross_change_check.py:120`
- `team-` directory checks: `scripts/repo_doctor.py:46`, `agora_env.py:359`
- human-approval path rules for auth and payment: `asdlc.config.yaml`
- 85 `../platform-core` references in 42 files, some asserted by layout guard tests

So the first PR of this phase changes the tools, not the directories: read units from `contexts.yaml`, and fail unless the manifest
count is 28 and every risk rule matches the same files as before.

- Verify per context: the counts above, GATE, unit tests of the moved units, their image builds, their e2e groups.
- Rollback: revert that context's PR. Contexts are independent of each other.

### Phase 6 (optional): service merges

None recommended now. Sharing into referral is the only candidate; it needs its own OpenSpec change with a data-move decision.

### Order

```
0 clear the way -> 1 map and rule -> 2 proto -> 3 workspace -> 4 extract -> STOP -> 5 move -> 6 merges
```

Phase 1 does not depend on 2 to 4. Phase 2 goes before 3 so the workspace starts without FE proto copies.
Phases 3 and 4 can swap if the spike finds problems.

## 7. Compared with doing less

| Option | Gets | Leaves | Verdict [J] |
|---|---|---|---|
| A. Nothing | no cost | 21 drifted proto copies, tarball steps | no |
| B. Phases 1 and 2 | named and checked contexts, one contract | FE tarballs and duplicates | good minimum |
| **C. Phases 1 to 4** | B plus one FE workspace, ready for mobile | `team-*` directory names | **recommended** |
| D. C plus phase 5 | directories match contexts | nothing major | only if navigation still hurts |
| E. Full rename with modules, images, groups | new names everywhere | offset migration, broken links to archived specs | reject |

What none of these fixes: of 27 changes that touch 14 or more units, 14 stay that wide after removing proto copies,
module files, lockfiles and tarballs [r]. They are bundled initiatives and repo-wide sweeps. Smaller PRs help there, not layout.

## 8. Decisions for the owner

| # | Question | Recommendation |
|---|---|---|
| 1 | How far to go? | Option C, then reassess |
| 2 | Accept the map with 10 contexts, splitting Messaging from Community and Analytics from AI? | Yes |
| 3 | Replace "new table, new repo" with the security, scaling or failure rule? | Yes |
| 4 | Merge sharing into referral? | Not now |
| 5 | One proto source without pinned versions? | Yes. One developer, one repo, and the tags were never made |
| 6 | Is a mobile app planned, for buyers, sellers or both, and does it need push? | Decide before any mobile package. Phases 1 to 4 do not depend on it |
| 7 | Keep `team-*` as deploy names for good? | Yes |

## 9. Follow-ups found, not part of this plan

- Seller login links to `/register`, which the seller app does not have
  (`team-frontend-seller/src/features/auth/LoginForm.tsx:80`; the app has only `(auth)/login`). Confirmed by reading [R], not run.
- GitOps manifests lack upstream addresses that payment, domain, promotion and identity require at start, and several
  NetworkPolicy lists omit real callers [R]. No effect locally; fix before any cluster deploy.

## 10. Pending

- FE workspace spike: decides phase 3 and its order with phase 4.
- Verifier for the layout review: items marked [r].
- Not measured by anyone: time lost to syncs and bumps, build duration, memory per service.

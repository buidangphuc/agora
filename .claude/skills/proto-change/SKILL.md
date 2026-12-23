---
name: proto-change
description: Make a change to the gRPC/proto contract the right way — edit it once in platform-core/packages/proto, lint + breaking-check, regenerate, then regenerate in every consuming team-* service. Use whenever an RPC or message needs to be added or changed. Enforces AGENTS.md rule #4 (contract is the single source of truth; never fork it, never hand-edit generated code).
disable-model-invocation: true
---

# Change the proto contract

A proto change is **cross-cutting**: it is defined once in platform-core and every
consumer regenerates. Read `AGENTS.md` §3 rule #4 first. Never hand-edit generated
code and never fork/duplicate a message into a service to "fix it locally".

## 0. Scope the change
- Which package? `platform-core/packages/proto/platform/<domain>/v1/`.
- Is it **breaking** (removed/renumbered field, changed type, removed RPC)? Breaking
  changes hit every consumer and need a coordinated rollout — call it out explicitly.
- Which services **consume** this message/RPC? Grep the workspace:
  `git grep -l "platform/<domain>/v1" -- '*buf.gen.yaml'`, plus `team-ai` when
  `PACKAGES` in `team-ai/scripts/gen_proto.py` lists the domain.

## Steps → verify

1. **Edit the source of truth only.** Change the `.proto` under
   `platform-core/packages/proto/platform/<domain>/v1/`. Add new fields with **new
   field numbers** (never reuse/renumber). Keep it additive when you can.
   → verify: the edit is under `platform-core/packages/proto`, nowhere else.

2. **Lint + breaking-check + generate in platform-core.**
   ```bash
   make contract-proto   # buf lint + breaking check + buf generate (go, python, ts, jvm)
   make contract-lint    # lint only
   make contract-check   # lint, breaking check and dashboards
   ```
   → verify: lint passes; if `buf breaking` flags something, either make it additive
   or confirm the coordinated breaking rollout with the user.

3. **Regenerate in each consuming unit.** Every consumer reads `platform-core/packages/proto` in place (ADR-0021);
   there are no copies to update. For every consumer found in step 0:
   ```bash
   make proto UNIT=contexts/audit/audit   # the one shared Go package, packages/go/gen, for every unit of the root module
   cd team-<name> && buf generate      # apps: npm run proto in any one (shared package fe-platform/packages/contract); team-ai: make proto
   ```
   A unit that starts to use a package needs it, and the packages it imports, under `paths` in its `buf.gen.yaml`
   (and `buf.gen.local.yaml`); for an app that is `fe-platform/packages/contract/buf.gen.yaml`.
   → verify: `platform-e2e/.venv/bin/python scripts/repo_doctor.py` reports no second `.proto` copy;
   `platform-core/packages/proto/consumer_codegen_test.sh` builds every consumer.

4. **Update call sites.** Adjust handlers/clients that use the new/changed field or
   RPC. New RPCs that expose or mutate protected data need a `RequireScopes` gate in
   the owning service (§4).
   → verify: `go build ./...` / `go test ./...` green in each touched service;
   `auth-scope-reviewer` subagent CLEAN if any RPC changed.

5. **Ship as a versioned platform-core PR.** The contract change is one PR to
   platform-core that affects everyone; consumer regenerations are their own PRs.
   → verify: `contract-boundary-reviewer` subagent reports CLEAN (no forked/duplicated
   contract, no hand-edited generated code).

## Guardrails
- The `guard-generated` hook will **block** direct edits to `**/generated/**` and
  `*.pb.go` — that's intentional. Regenerate instead.
- If this is part of an OpenSpec change, keep the delta spec and `FEATURES.yaml` in
  sync (`AGENTS.md` §9b).

---
name: proto-change
description: Make a change to the gRPC/proto contract the right way — edit it once in contracts, lint + breaking-check, regenerate, then regenerate in every consumer. Use whenever an RPC or message needs to be added or changed. Enforces AGENTS.md rule #4 (contract is the single source of truth; never fork it, never hand-edit generated code).
disable-model-invocation: true
---

# Change the proto contract

A proto change is **cross-cutting**: it is defined once in `contracts` and every
consumer regenerates. Read `AGENTS.md` §3 rule #4 first. Never hand-edit generated
code and never fork/duplicate a message into a service to "fix it locally".

## 0. Scope the change
- Which package? `contracts/platform/<domain>/v1/`.
- Is it **breaking** (removed/renumbered field, changed type, removed RPC)? Breaking
  changes hit every consumer and need a coordinated rollout — call it out explicitly.
- Which services **consume** this message/RPC? Grep the workspace:
  `git grep -l "gen/platform/<domain>/v1" -- '*.go'` for the Go units,
  `git grep -l "platform/<domain>/v1" -- '*buf.gen.yaml'` for the web apps, plus `ai` when
  `PACKAGES` in `contexts/ai/ai/scripts/gen_proto.py` lists the domain.

## Steps → verify

1. **Edit the source of truth only.** Change the `.proto` under
   `contracts/platform/<domain>/v1/`. Add new fields with **new
   field numbers** (never reuse/renumber). Keep it additive when you can.
   → verify: the edit is under `contracts`, nowhere else.

2. **Generate.** Every consumer reads `contracts` in place (ADR-0021); there are no copies to update.
   ```bash
   make proto          # Go for every unit, TypeScript for the three apps; ai generates its own before its tests
   ```
   The Go template covers every package. An app that starts to use a package needs it, and the packages it imports,
   under `paths` in `packages/web/contract/buf.gen.yaml`; `ai` needs it in `PACKAGES` of `scripts/gen_proto.py`.
   → verify: `contracts/consumer_codegen_test.sh` builds every consumer.

3. **Lint and breaking check** run in the CI of `contracts`; to look before: `(cd contracts && buf lint)`.
   → if `buf breaking` flags something, either make it additive or confirm the coordinated breaking rollout with the user.

4. **Update call sites.** Adjust handlers/clients that use the new/changed field or
   RPC. New RPCs that expose or mutate protected data need a `RequireScopes` gate in
   the owning service (§4).
   → verify: `go build ./...` / `go test ./...` green in each touched service;
   `auth-scope-reviewer` subagent CLEAN if any RPC changed.

5. **Ship as a versioned contract PR.** The contract change is one PR to
   `contracts` that affects everyone; generated code is gitignored, so
   only call-site changes in the consumers are committed, in their own PRs.
   At a promotion `tools/devenv/compat.py` compares the contracts of direct calls and refuses a context that moves without
   its caller or provider: release all contexts it names in one call, in `dev` first.
   → verify: `contract-boundary-reviewer` subagent reports CLEAN (no forked/duplicated
   contract, no hand-edited generated code).

## Guardrails
- The `guard-generated` hook will **block** direct edits to `**/generated/**` and
  `*.pb.go` — that's intentional. Regenerate instead.
- If this is part of an OpenSpec change, keep the delta spec and `FEATURES.yaml` in
  sync (`AGENTS.md` §9b).

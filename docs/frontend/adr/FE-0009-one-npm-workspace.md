# FE-0009: One npm workspace delivers the shared packages

Status: accepted, 2026-12-23; its publishing part (the `.changeset/` bullet and the "Reopen" line) is superseded the same day: npm publishing is dropped and every package is private. Supersedes the delivery part of FE-0004 (consumers inside this repository install from a registry) and of FE-0006 (vendored tarballs, images built from the app directory). Amends FE-0008 (`@fe-platform/checks` is a workspace package, not a vendored one). The rest of those ADRs stands.

Concern: tooling, boundary

Change: commit `244f9f722`

## Context

FE-0006 packed five packages into tarballs committed in three apps, because each image was built from its own directory. Every change to a shared package needed a re-pack, fifteen binary files, three hand-edited lockfile hashes and four installs, and the four lockfiles drifted apart in 25 packages.

## Decision

- The repository root SHALL be the only npm workspace: the three apps, `packages/web` and the packages and the template in it, with one `package-lock.json`. Shared dev tools and `overrides` live in the root `package.json`; npm ignores `overrides` anywhere else.
- Apps SHALL depend on `@fe-platform/*` with the range `*`, so npm always links the workspace package and never asks a registry for the name.
- Images SHALL build from the repository root. Each Dockerfile has its own `Dockerfile.dockerignore` allow-list. `recsys` has one too, and there is no root `.dockerignore`.
- The React patches SHALL live once in `packages/web/scripts/patch-next.mjs`. Every app's `dev` and `build` run it, because the apps share one `next`. The seller and admin apps therefore also get the boundary patch, which only the buyer app had. The same file patches the manifest plugin of Next: it left out a client component whose webpack module id is 0, so its page failed although the build had succeeded.
- `.changeset/` moves to the repository root, where the changesets CLI looks for it. The published packages, their versions and the registry flow of FE-0004 stay for consumers outside this repository.

## Alternatives considered

- **Keep the tarballs:** works, but every shared change keeps its re-vendor cost.
- **A shared authenticated registry:** none is available, and it adds a publish step to each change.
- **Move the apps to `apps/` and the packages to `packages/`:** the same result with thousands of changed path references. Done later the same day, with the move of the whole repository to bounded contexts (`docs/adr/0020-bounded-contexts-and-service-boundaries.md`).

## Hard constraints

- One lockfile, and one version each of `react`, `react-dom`, `next` and `vitest`.
- `nwsapi` stays at 2.2.28; 2.2.27 breaks a Select test.
- A script in `packages/web/package.json` never uses `npm run --workspaces`: `packages/web` is itself a member, so the script would call itself without end. It names the packages with `-w`.
- Tailwind `content` points at `../../packages/web/*`, not at `node_modules/@fe-platform`, and leaves out tests and `states.tsx`. A wrong path drops classes without an error.
- The patch scripts resolve `next` from the working directory and fail when they find nothing to patch.
- `outputFileTracingRoot` is the repository root, so the server entry in the standalone output is `<app>/server.js`.

## Verification

- `packages/web/scripts/workspace.test.mjs`: members, one lockfile, versions, links, typecheck list, tracing root.
- `packages/web/scripts/app-css.test.mjs`: every class of the shared packages reaches each app's CSS.
- `packages/web/scripts/patch-next.test.mjs`: patched, idempotent, and red when nothing matches.
- `tools/asdlc/tests/test_compose_lint.py`: build context and ignore lists.
- `tools/asdlc/tests/test_agora_env.py`: the tools use the root `node_modules`.

## Consequences

- A change to a shared package reaches the apps at once, in one commit, and must keep all three apps green in that commit.
- A change to the lockfile or a shared package rebuilds all three images.
- `npm ci` at the root installs everything (about 660 MB) once instead of four times.
- Reopen when an app leaves this repository; it then installs the published packages (FE-0004).

## 1. Platform (wave 0)

- [x] 1.1 Create `fe-platform/packages/checks` (`scanImports`, `scanTree`, walker, `fe-checks` bin; existing tests stay in `scripts/checks.test.mjs` through the re-export, new ones in `packages/checks/src/boundaries.test.mjs`); `scripts/check-boundaries.mjs` calls it; verify `npm run boundaries` output is unchanged
- [x] 1.2 Extend the view rule for app paths and add `async-boolean-state` with failing-first tests (INV-2, INV-4)
- [x] 1.3 Add `useAsyncAction` with tests (INV-3, error matrix); export, catalog, changesets for `ui` and `checks`
- [x] 1.4 Add `fe-platform-checks.tgz` to `scripts/vendor.mjs`; write ADR-0008, update `frontend.md`, `project.md`; verify `npm run check` (INV-7)

## 2. Apps (wave 1, one track per app: team-frontend, team-frontend-seller, team-frontend-admin)

- [ ] 2.1 Add the `@fe-platform/checks` dev dependency and `fe-checks boundaries` to `check`; record the starting violation count
- [ ] 2.2 Make every `*View.tsx` props-only (split a container or rename); verify zero `view-imports-data`
- [ ] 2.3 Move pure helpers and their tests to `features/<name>/domain/`; verify zero `domain-imports-framework`
- [ ] 2.4 Replace pending hooks and in-flight booleans with `useAsyncAction`; delete the five hook files; verify zero `async-boolean-state` (INV-5)
- [ ] 2.5 Run the app's `npm run check` and `npm run build`; verify both exit 0 with unit assertions unchanged (INV-1, INV-6)

## 3. End to end (wave 2)

- [ ] 3.1 Bring up a feature env from the worktree and run the buyer, seller and admin e2e suites; verify green (INV-6)
- [ ] 3.2 Update `docs/agents/project.md` (frontend apps check line) and the apps' READMEs where they name moved files

## 1. Boundary rules

- [x] 1.1 Add `view-imports-data` and `domain-imports-framework` to `scripts/check-boundaries.mjs` with tests in `scripts/checks.test.mjs` (violations, allowed imports, type-only imports, test files exempt); verify the new tests fail before the rules exist and pass after

## 2. Stepper engine

- [x] 2.1 Add `packages/ui/src/stepperReducer.ts` with `stepperReducer.test.ts` (INV-4)
- [x] 2.2 Add `packages/ui/src/useStepperEngine.ts` with `useStepperEngine.test.tsx` (INV-5, INV-6, INV-7, error matrix); export from `index.ts`
- [x] 2.3 Add a minor changeset for `@fe-platform/ui`; run `npm run catalog`; verify the catalog lists `useStepperEngine` as a client hook

## 3. Documents

- [x] 3.1 Write `docs/design-template.md`, `docs/ADR/0000-template.md` and ADR-0007
- [x] 3.2 Extend `docs/agents/frontend.md` (layers, status union, late async, screenshot rule, tests) and point `AGENTS.md` and `docs/agents/project.md` at the new documents and rules
- [x] 3.3 Add frontend design rules to `openspec/config.yaml`

## 4. Template app

- [x] 4.1 Move the pure modules from `templates/app/lib/` to `templates/app/domain/` and update importers; `formatPrice` leaves `lib/products.ts`
- [x] 4.2 Extract `ProductsView.tsx`, `DashboardView.tsx` and `CheckoutView.tsx`; verify `npm run boundaries` reports zero violations (INV-3)

## 5. Release and gate

- [x] 5.1 Run `npm run vendor` and refresh the three apps' lockfiles; verify `npm run vendor:check`
- [x] 5.2 Run `npm run check` in `fe-platform` and `npm run build -w templates/app`; verify both exit 0

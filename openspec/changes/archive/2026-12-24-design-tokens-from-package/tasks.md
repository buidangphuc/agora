## 1. Spec

- [x] 1.1 Red check: the spec and two buyer feature entries name `#ee4d2d` or `rgb(238, 77, 45)`, which no token has
- [x] 1.2 Tier 1 requirement points to `packages/web/tokens`; the scenario expects the value of the package

## 2. Verification

- [x] 2.1 `apps/buyer/src/app/tokens.test.ts` passes unchanged
- [x] 2.2 `openspec validate --strict`, `spec_sync.py --strict`, FEATURES.yaml entries, READMEs

## 1. Packages

- [x] 1.1 `packages/contract`: codegen, client factory, errors, action result, Vietnam time, view mappers, with the moved tests
- [x] 1.2 `packages/gateway-server`: the shared server helpers, with the moved tests
- [x] 1.3 Boundary rule `contract-imports-platform` and `platform-neutral.test.ts`

## 2. Consumers

- [x] 2.1 The three apps and the template import from the packages; own codegen and `@fe-platform/api-client` removed
- [x] 2.2 `agora_env.py`, `red_first.sh`, contract test scripts and the platform CI workflow

## 3. Docs and verification

- [x] 3.1 `fe-platform/docs/ADR/0010-contract-and-gateway-server-packages.md`, READMEs, agent docs, test paths in specs and FEATURES
- [x] 3.2 `npm run check` and `npm run build` per app, `fe-platform` check

## Why

`ui-design-tokens` still requires the orange palette (`#ee4d2d`) that FE-0005 dropped on 2026-10-30. The code reads every brand
colour from `packages/web/tokens`, which is indigo, and the test that the scenario names compares with the package. The spec
is the only place that still promises the old colour, so a reader who follows it would break the test.

## What Changes

- The Tier 1 requirement names `packages/web/tokens` as the source of the colour values and copies none of them.
- The scenario of the brand scale expects the value of the package, which its named test already checks.
- Two feature entries of the buyer app say the same.

## Capabilities

### Modified Capabilities
- `ui-design-tokens`

## Impact

`openspec`, `apps/buyer/FEATURES.yaml` and the UI documents. No code, contract, data or configuration change.

## Non-goals

- The raw values that `packages/web/config/src/tailwind.ts` still holds are not moved to the package.

## Non-functional requirements

- None changes: the built CSS is the same before and after.

## Data classification

No data is collected, stored, logged or sent.

## Threat model

- No new input, endpoint or permission, so there is no new threat.

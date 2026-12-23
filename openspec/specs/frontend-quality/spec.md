# frontend-quality Specification

## Purpose

The frontend-quality capability defines the `team-frontend` unit/component test tier — the layer the
test pyramid was missing (strong Go backend unit tests and strong platform-e2e coverage, but nothing
in between for the frontend). It gives fast, isolated coverage of the logic the frontend owns: the
Server Actions (`src/features/*/actions.ts`) and the gateway data layer (`src/lib/gateway/*.ts`) that
shapes every request/response between the browser and the gateway. End-to-end user journeys remain in
platform-e2e; this tier is isolated unit tests with the gateway transport and Next.js request APIs
mocked.

## Requirements

### Requirement: team-frontend has a unit test runner

`team-frontend` SHALL provide a unit test runner (Vitest + React Testing Library, jsdom environment)
invoked by a `test` script, so isolated tests run in seconds without the full stack. The runner SHALL
be wired so it can run in the existing quality pipeline alongside Biome and `tsc`. The quality gate
`npm run check` SHALL run Biome, `tsc --noEmit`, the token lint and Vitest, and SHALL exit 0 on the main
line of development.

#### Scenario: Test script runs the unit suite

- **WHEN** a developer runs `npm test` (`vitest run`) in `team-frontend`
- **THEN** the Vitest suite executes against jsdom and reports pass/fail, with no dependency on a running
  gateway or backend
- **VERIFIED BY**: `fe-platform/packages/contract/src/action-result.test.ts` `fail() narrows to an error and exposes no data`

#### Scenario: The quality gate is green

- **WHEN** a developer runs `npm run check` on the branch after this change
- **THEN** Biome, `tsc --noEmit`, the token lint and Vitest all pass and the command exits 0
- **VERIFIED BY**: `fe-platform/packages/checks/src/tokens.test.mjs` `flags arbitrary values and reports the line and token`

### Requirement: Server Actions and gateway wrappers are unit-tested

The Server Actions in `src/features/*/actions.ts` (all nine: address, assistant, auth, cart, chat,
engagement, listing, order, review) and the gateway client wrappers in `src/lib/gateway/*.ts` SHALL have
unit tests that mock the ConnectRPC transport and Next.js request APIs, asserting input validation,
that the correct gateway call is made, and that success and error results are shaped as callers expect.

#### Scenario: An action's success and error paths are covered

- **WHEN** the suite runs a test for a Server Action with the gateway wrapper mocked to succeed, and again
  mocked to fail
- **THEN** the success case asserts the action returns the expected result and the correct wrapper was
  called with mapped inputs, and the failure case asserts the action returns the expected error shape
  (no unhandled rejection)

#### Scenario: A gateway wrapper maps to its client call

- **WHEN** the suite runs a test for a `src/lib/gateway/*.ts` wrapper with its ConnectRPC client mocked
- **THEN** it asserts the wrapper invokes the right RPC with the mapped request and normalizes the
  response/error, without a real network call

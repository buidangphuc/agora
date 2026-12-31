# frontend-quality Specification

## Purpose

The frontend-quality capability defines the `buyer` unit/component test tier — the layer the
test pyramid was missing (strong Go backend unit tests and strong e2e coverage, but nothing
in between for the frontend). It gives fast, isolated coverage of the logic the frontend owns: the
Server Actions (`src/features/*/actions.ts`) and the gateway data layer (`src/lib/gateway/*.ts`) that
shapes every request/response between the browser and the gateway. End-to-end user journeys remain in
e2e; this tier is isolated unit tests with the gateway transport and Next.js request APIs
mocked.

## Requirements

### Requirement: buyer has a unit test runner

`buyer` SHALL provide a unit test runner (Vitest + React Testing Library, jsdom environment)
invoked by a `test` script, so isolated tests run in seconds without the full stack. The runner SHALL
be wired so it can run in the existing quality pipeline alongside Biome and `tsc`. The quality gate
`npm run check` SHALL run Biome, `tsc --noEmit`, the token lint and Vitest, and SHALL exit 0 on the main
line of development.

#### Scenario: Test script runs the unit suite

- **WHEN** a developer runs `npm test` (`vitest run`) in `buyer`
- **THEN** the Vitest suite executes against jsdom and reports pass/fail, with no dependency on a running
  gateway or backend
- **VERIFIED BY**: `packages/web/contract/src/action-result.test.ts` `fail() narrows to an error and exposes no data`

#### Scenario: The quality gate is green

- **WHEN** a developer runs `npm run check` on the branch after this change
- **THEN** Biome, `tsc --noEmit`, the token lint and Vitest all pass and the command exits 0
- **VERIFIED BY**: `packages/web/checks/src/tokens.test.mjs` `flags arbitrary values and reports the line and token`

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

### Requirement: Each web setting has one documented way to be set

The README of each web app SHALL list every setting the app reads and say if it is read at build or at run time. A build argument of the app's
Dockerfile SHALL be listed as `build`, and a `NEXT_PUBLIC_` setting without a build argument as `runtime`. Compose SHALL pass a build setting only as a
build argument, because a value in the container environment has no effect on the built image.

#### Scenario: Settings in the README match the Dockerfile
- **WHEN** the unit suite compares the build arguments of each Dockerfile with the settings table of the README
- **THEN** every build argument is listed as `build` and every other `NEXT_PUBLIC_` setting as `runtime`, else the test fails
- **VERIFIED BY**: `packages/web/scripts/app-settings.test.mjs` `lists every build argument as build and every other public setting as runtime`

#### Scenario: Compose passes build settings as build arguments
- **WHEN** the unit suite reads the web services of the compose file
- **THEN** no build setting is in a container environment, and the public URL of the buyer app is a build argument of the buyer and the seller image
- **VERIFIED BY**: `packages/web/scripts/app-settings.test.mjs` `passes build settings as build arguments only`

### Requirement: Server actions show no backend text for an error or a refused voucher

The server actions of the buyer and seller apps SHALL choose the text of an `order` refusal by `ErrorInfo.reason` of domain `order` and SHALL NOT decide anything on the message text of an `order` error. Any error without its own Vietnamese text SHALL be shown as "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại."; the backend message of an error SHALL NOT reach the user. Two error texts that the backend writes for users stay: the deletion blocker of `requestDeletionAction` and the Vietnamese refusal of `redeemReferralAction`. A voucher preview that answers `valid = false` is not an error: the cart voucher dialog and the checkout voucher fields SHALL show the Vietnamese text of its `refusal`, one text per value of `VoucherRefusal`, and "Mã giảm giá không hợp lệ." for a value that the build does not know. A preview call that fails SHALL be shown as `VOUCHER_REFUSAL_UNAVAILABLE`, and a blank code SHALL be refused as `VOUCHER_REFUSAL_CODE_REQUIRED` without a call.

#### Scenario: Action errors: a buyer sees the text of the refusal reason
- **WHEN** `checkoutAction` is refused with `OUT_OF_STOCK`, `OWN_LISTING`, `VOUCHER_REJECTED`, `RESERVATION_LOST` or `CHECKOUT_DISABLED` and any message text
- **THEN** it returns the fixed Vietnamese text of that reason
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `shows its own text`

#### Scenario: Action errors: an order service without reasons gets the generic message
- **WHEN** an order service that does not send reasons yet refuses a checkout with only the text "price changed", "address changed" or "address not found"
- **THEN** `checkoutAction` returns the generic message and no recovery flag
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `gets the generic message`

#### Scenario: Action errors: a reason of another service is ignored
- **WHEN** a refusal carries reason `PRICE_CHANGED` with domain `payment`
- **THEN** `checkoutAction` returns the generic message without `priceChanged`
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `a reason of another service is not read as an order reason`

#### Scenario: Action errors: a seller sees the text of the refusal reason
- **WHEN** a return change is refused with `RETURN_STATUS_NOT_ALLOWED` or `ORDER_STATUS_NOT_ALLOWED`
- **THEN** the seller action returns the fixed Vietnamese text of that reason
- **VERIFIED BY**: `apps/seller/src/features/seller/returnActions.test.ts` `shows its own text`

#### Scenario: Action errors: an unexpected save error hides the backend text
- **WHEN** `saveListingAction` fails with an unknown error "db exploded"
- **THEN** it returns the generic message and the text "db exploded" is not shown
- **VERIFIED BY**: `apps/seller/src/features/listing/actions.test.ts` `an unknown save error returns the generic message, never err.message`

#### Scenario: Action errors: a voucher refusal is shown in Vietnamese
- **WHEN** `previewVoucherAction` answers `valid = false` with `VOUCHER_REFUSAL_EXPIRED`
- **THEN** the voucher dialog shows "Mã giảm giá đã hết hạn." in the field error and the toast
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `V28b: a refusal other than inactive has its own Vietnamese text`

#### Scenario: Action errors: every voucher refusal has its own text
- **WHEN** the text of each value of `VoucherRefusal`, of the unspecified value and of an unknown number is read
- **THEN** every named value has its own Vietnamese text, and the other two show "Mã giảm giá không hợp lệ."
- **VERIFIED BY**: `packages/web/contract/src/views/voucher-refusals.test.ts` `has its own Vietnamese text for every refusal of the contract`, `shows the generic text for a refusal that this build does not know`

#### Scenario: Action errors: a voucher that cannot be checked says so
- **WHEN** the preview call fails, and when the buyer sends a blank code
- **THEN** the first is refused as `VOUCHER_REFUSAL_UNAVAILABLE` without the message of the error, and the second as `VOUCHER_REFUSAL_CODE_REQUIRED` with no call
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/promotion.test.ts` `a failed check says that the voucher could not be checked, never err.message`, `apps/buyer/src/features/voucher/actions.test.ts` `refuses a blank code with CODE_REQUIRED and makes no call`

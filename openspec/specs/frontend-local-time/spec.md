# frontend-local-time Specification

## Purpose
TBD - created by archiving change vietnam-time-and-frontend-guards. Update Purpose after archive.

## Requirements

### Requirement: Dates shown to users are in Vietnam time

The buyer, seller and admin apps SHALL format every date and time shown to a user in `Asia/Ho_Chi_Minh`, on the server and in the browser, through the app's one helper `src/domain/dateTime.ts` or the `@fe-platform/contract/date-time` functions that the buyer and seller helpers re-export. No other source file of an app or of `@fe-platform/contract` SHALL format a date.

#### Scenario: Local time: An order placed late in the UTC day shows the Vietnam day to the buyer
- **WHEN** the buyer app runs on a UTC host and reads an order created and paid at 2026-01-01T18:30:00Z
- **THEN** both times read `01:30:00 2/1/2026`
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `getOrder shows placement and payment times in Vietnam time on a UTC host`

#### Scenario: Local time: An order placed late in the UTC day shows the Vietnam day to the seller
- **WHEN** the seller app runs on a UTC host and reads an order created and paid at 2026-01-01T18:30:00Z
- **THEN** both times read `01:30:00 2/1/2026`
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `getOrder shows placement and payment times in Vietnam time on a UTC host`

#### Scenario: Local time: The cockpit shows order times in Vietnam time
- **WHEN** the admin cockpit shows an order paid at 08:30:15 UTC
- **THEN** the row reads `15:30:15 (UTC+7)`
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `renders the order count, GMV, recent orders and traces from the payload`

#### Scenario: Local time: A welcome voucher ends with its Vietnam day
- **WHEN** the buyer app runs on a UTC host, a welcome voucher ends today and it is 00:30 on the next day in Vietnam
- **THEN** the welcome panel does not offer the voucher
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W24 a voucher ends with its Vietnam day on a UTC host`

#### Scenario: Local time: A date format outside the helper fails the build
- **WHEN** a source file other than `src/domain/dateTime.ts` formats a date
- **THEN** the unit suite of that app fails and names the file
- **VERIFIED BY**: `apps/buyer/src/domain/dateTimeUsage.test.ts` `lives only in the shared Vietnam-time helper`

#### Scenario: Local time: A date format in a shared mapper fails the build
- **WHEN** a hand-written source file of `@fe-platform/contract` other than `src/date-time.ts` formats a date
- **THEN** the unit suite of `packages/web` fails and names the file
- **VERIFIED BY**: `packages/web/contract/src/date-time-usage.test.ts` `lives only in the shared date-time module`

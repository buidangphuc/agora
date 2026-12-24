# frontend-local-time Specification

## Purpose
Shows and reads every date and time of the web apps in Vietnam time, whatever the time zone of the server or the browser.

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

### Requirement: Times typed by a user are read as Vietnam time

The seller and admin apps SHALL read every `datetime-local` value as `Asia/Ho_Chi_Minh` through `parseVnDateTimeLocal` and SHALL write an instant into such a field through `toVnDateTimeLocal`, both of `@fe-platform/contract/date-time`. The parser SHALL accept only `YYYY-MM-DDTHH:mm`. The two functions SHALL be exact inverses in every time zone.

#### Scenario: Local time: A typed time is the same instant in every zone
- **WHEN** a user types `2026-11-01T08:00` on a host in UTC, America/Los_Angeles or Asia/Ho_Chi_Minh
- **THEN** the instant is 2026-11-01T01:00:00Z, and writing it back into the field gives `2026-11-01T08:00`
- **VERIFIED BY**: `packages/web/contract/src/date-time.test.ts` `reads and writes the typed value as Vietnam time on a %s host`

#### Scenario: Local time: A malformed typed time is refused
- **WHEN** the value is empty, has no time, has seconds or a zone, or names a month or hour that does not exist
- **THEN** the parser returns no instant
- **VERIFIED BY**: `packages/web/contract/src/date-time.test.ts` `rejects %j`

#### Scenario: Local time: An unreadable instant leaves the field empty
- **WHEN** a stored time cannot be read as an instant
- **THEN** the field value is empty
- **VERIFIED BY**: `packages/web/contract/src/date-time.test.ts` `writes an unreadable instant as an empty field`

## ADDED Requirements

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

## Why

Several things that users see today are wrong or missing:

- Order, payment, chat and session times are formatted in the zone of the host. The containers run in UTC, so they show 7 hours early, and dates between 00:00 and 07:00 show the previous day. Notification deadlines have the same defect.
- "Đăng ký ngay" on the seller login page opens a page that does not exist (404), and the form speaks to a shopper.
- Buyer and seller pages can be framed by another site, the buyer login ignores `next`, and `safeNext` accepts a tab that a browser strips, which turns a path into another origin.
- When a server action throws, `useAsyncAction` drops the error: no log and no message.

## What Changes

- `team-notification` formats both deadlines in `Asia/Ho_Chi_Minh` and embeds the zone database.
- Each app formats dates only in `src/domain/dateTime.ts`; a unit test fails when another file formats a date, in the apps and in `@fe-platform/contract`. The admin cockpit and tracking panel change from UTC to Vietnam time, labelled `(UTC+7)`.
- The seller register link opens the buyer app; the unused `registerPath` and `registerAction` of the seller app are deleted.
- `frame-ancestors 'none'` in the buyer and seller policy; the buyer login accepts `next`; `safeNext` rejects control characters.
- `useAsyncAction` logs a thrown error and calls the `onError` of the new `AsyncActionProvider`, which each app wires to a generic error toast. `run()` returns the same value as before.

## Capabilities

### New Capabilities
- `frontend-local-time`
- `frontend-framing-policy`
- `frontend-action-errors`

### Modified Capabilities
- `notification-order-work`, `login-return`, `frontend-sso-handoff`

## Impact

`team-notification`, `team-frontend`, `team-frontend-seller`, `team-frontend-admin`, `fe-platform` (`ui`, `session`, app template) and the vendored tarballs. No contract, data or configuration change.

## Non-goals

- Back-in-stock alerts after a stock event stay as they are (owner decision).
- `run()` does not learn the `{ ok, error }` shape of an action (ADR-0008).
- The seller flash-sale and voucher forms still read `datetime-local` in the browser's zone.

## Non-functional requirements

- No new dependency and no extra request; the notification binary grows by the embedded zone database (about 450 KB).

## Data classification

No new data is collected, stored or sent. The thrown error goes to the browser console only; the toast carries no detail.

## Threat model

- Clickjacking of signed-in buyer and seller pages: closed by `frame-ancestors 'none'`.
- Open redirect through `next` with a stripped control character: closed by `safeNext`; the buyer login checks `next` with `safeReturnUrl`.
- Authorization rules are unchanged.

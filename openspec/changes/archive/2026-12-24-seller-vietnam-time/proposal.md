## Why

- The voucher and flash-sale forms of the seller app read a typed time in the zone of the browser. A seller whose computer is not in UTC+7 creates a promotion that starts at the wrong hour, and the lists show only the day, so the mistake is not visible.
- After a subscription the app always says "Đã đăng ký gói". When the server completes an earlier paid attempt, another plan becomes active, and a downgrade keeps the current plan until the period ends. The seller is told neither.
- A document refused with `document_type_invalid` shows the generic text, so the seller does not know to send another type of document.

## What Changes

- `@fe-platform/contract/date-time` gets `parseVnDateTimeLocal` and `toVnDateTimeLocal`, the only code that reads or writes a `datetime-local` value. The seller forms use the parser; the three parsers and the formatter of the admin app are replaced by the pair.
- Both seller forms label the fields `(giờ Việt Nam)`; the voucher and flash-sale rows show the hour.
- `subscribeAction` returns the subscription that the server answered, with its plan id. The toast compares plan ids: the requested plan, a downgrade that starts later, a paid plan that has already lapsed, or a warning that names another active plan. The shared toast gets the `warning` tone.
- The period end on the plans page, in the downgrade dialog and in the cancel dialog is the Vietnam day. It was the UTC day, which is one day early for a period that ends before 07:00.
- `document_type_invalid` has its own text. `suspected_fraud` and `other` keep the generic one.

## Capabilities

### Modified Capabilities
- `frontend-local-time`, `seller-marketing-hub`, `seller-plan-ui`, `seller-kyc-ui`

## Impact

`packages/web` (`contract`, `ui`), `apps/seller`, `apps/admin`, `e2e`. No contract, data, event or configuration change.

## Non-goals

- The seller app has no edit form for a voucher or a flash sale.
- The seller is not told that a document was refused for suspected fraud.
- The backend rules of an upgrade, a downgrade and a resumed payment stay as they are.

## Non-functional requirements

- No new dependency and no extra request: the plan id comes from the answer of `Subscribe` and `GetMySubscription`, which the page already reads.
- The parser gives the same instant on a server and in a browser of any zone.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- A tampered time in the browser changes nothing new: the promotion service validates the window and the owner, as before.
- `suspected_fraud` stays hidden behind the generic text, so a fraudster learns nothing from the refusal.
- Authorization rules are unchanged.

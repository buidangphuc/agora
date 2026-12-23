# frontend-action-errors Specification

## Purpose
TBD - created by archiving change vietnam-time-and-frontend-guards. Update Purpose after archive.

## Requirements

### Requirement: A thrown action is logged and shown

When a `useAsyncAction` task throws, the hook SHALL log the error and call the `onError` of `AsyncActionProvider`, and `run()` SHALL still resolve `{ ok: false }`. Each app SHALL show one toast "Đã có lỗi xảy ra. Vui lòng thử lại." without the error's detail. A Next.js redirect or not-found error SHALL NOT be logged or shown.

#### Scenario: Action errors: The buyer sees a generic error
- **WHEN** an action of the buyer app throws
- **THEN** one error toast reads "Đã có lỗi xảy ra. Vui lòng thử lại." and shows no detail of the error
- **VERIFIED BY**: `fe-platform/packages/ui/src/adapters/ToastProvider.test.tsx` `shows a generic error toast when an action throws`

#### Scenario: Action errors: The seller sees a generic error
- **WHEN** an action of the seller app throws
- **THEN** one error toast reads "Đã có lỗi xảy ra. Vui lòng thử lại." and shows no detail of the error
- **VERIFIED BY**: `fe-platform/packages/ui/src/adapters/ToastProvider.test.tsx` `shows a generic error toast when an action throws`

#### Scenario: Action errors: The admin sees a generic error
- **WHEN** an action of the admin app throws
- **THEN** one error toast reads "Đã có lỗi xảy ra. Vui lòng thử lại." and shows no detail of the error
- **VERIFIED BY**: `fe-platform/packages/ui/src/adapters/ToastProvider.test.tsx` `shows a generic error toast when an action throws`

#### Scenario: Action errors: A redirect is not an error
- **WHEN** an action ends in a Next.js redirect
- **THEN** no toast is shown and nothing is logged
- **VERIFIED BY**: `fe-platform/packages/ui/src/adapters/ToastProvider.test.tsx` `stays quiet when an action redirects`

## Why

A disabled button looks like an enabled one and an invalid field keeps its grey border, because two utility classes set the same property and the order of the CSS picks the wrong one. Labels differ by component, information is written in the disabled text colour, money is written in two ways, and every screen builds its own confirmation, refund lines, text area, money field and file picker.
This is package UI-A of `plans/ui-system/plan.md`, section 5.3. The findings are those of `plans/ui-system/findings.json` with `UI-A`.

initiative: ui-system

## What Changes

- A disabled or loading `Button` is faded and has no hover in every variant; an invalid `Input`, `NativeSelect` and `Select` have a red border. The class maps hold one state at a time.
- `Input`, `NativeSelect`, `FormItem` and the legend of `RadioGroup` share one label style. The disabled text colour is left for disabled controls and decoration.
- One money formatter, `formatMoney` of the contract package (`100.000đ`). `format.ts` of `ui` and the hand-made formatters go, and the e2e literals follow.
- New adapters: `ConfirmDialog`, `RefundQuote`, `Textarea`, `MoneyField`, `FileUpload`, `ReasonField`. `focusFirstError` and `useLeaveGuard` move from seller into `ui`. `Toast` stays at least 5 s and stops on hover and focus; `ConfirmDialog` shows its error in the dialog, not as a toast.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `ui-components`: states, labels, colour of information, money, the new components and the toast.
- `ui-seller`, `seller-plan-ui`, `ui-cart-checkout`, `seo-metadata`, `ops-cockpit`, `frontend-referral-invite`, `undo-words`: the written form of money.

## Impact

`packages/web/tokens`, `packages/web/ui`, and in `apps/*` the money formatter calls and the lines that used the disabled text colour. No service, no proto. UI-B edits other files of `ui` at the same time.

## Non-goals

- Moving the screens to the new components: the packages of R2 and R3.
- Refusing new copies in the checks: package `ui-checks`.
- A new look: colours, font and radii stay.

## Non-functional requirements

- Every control is at least 44 px high.
- Every new component passes the axe check in its normal, failed and open state.
- Text that carries information has a contrast of at least 4.5 on the surfaces of the light theme.
- No new dependency.

## Data classification

No new data. `FileUpload` handles files that the screens already send, among them KYC documents (personal data); it keeps a preview in the browser only and writes no file name or content to a log.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money and goods | Mistake or Tampering: two clicks run an action twice | `ConfirmDialog` is locked while it runs and calls `onConfirm` once |
| Money and goods | Mistake: staff believe a failed action succeeded | The dialog stays open with the error and the input after a failure or a throw; `ConfirmDialog` shows no toast for an error |
| Money | Mistake: a wrong amount is typed or sent | `MoneyField` shows separators and a read-back and submits a whole number |
| Uploaded files | Information disclosure: a file or its name reaches a log | Nothing is logged; the preview is a local object URL |
| Limits | Tampering: a client skips a limit of a field or a file | The service checks every limit again; the component limit is only help |

## Rollout and rollback

Part of the one pull request of the initiative, released with the apps. A fault is fixed forward or the commit is reverted.

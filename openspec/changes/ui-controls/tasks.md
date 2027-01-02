Package UI-A of `plans/ui-system/plan.md`. Each task is red first.

## 1. States, labels and colour

- [x] 1.1 Red then green: `packages/web/ui/src/controls.styles.test.tsx` compiles the Tailwind CSS of the apps and reads the winning declarations of `Button`, `Input`, `NativeSelect` and `Select` (unit)
- [x] 1.2 Red then green: one label style for `Input`, `NativeSelect`, `FormItem` and the `RadioGroup` legend (unit)
- [x] 1.3 Red then green: `packages/web/ui/src/disabled-colour.test.ts`; the class maps and the apps move information to the secondary text colour (unit)

## 2. Money

- [x] 2.1 `formatMoney` of the contract package in every app and in `ui`; `format.ts` of `ui`, the hand-made formatters and their tests go (unit)
- [x] 2.2 The e2e literals that read the old form (e2e)

## 3. Components

- [x] 3.1 `ConfirmDialog` with tests, axe check and state page entry (component)
- [x] 3.2 `RefundQuote` from the quote view model (component)
- [x] 3.3 `Textarea`, `ReasonField` (component)
- [x] 3.4 `MoneyField` (component)
- [x] 3.5 `FileUpload` (component)
- [x] 3.6 `focusFirstError` in `ui`; `useLeaveGuard` moves from seller into `ui` (unit)
- [x] 3.7 `Toast`: at least 5 s, stops on hover and focus (component)

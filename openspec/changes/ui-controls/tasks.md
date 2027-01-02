Package UI-A of `plans/ui-system/plan.md`. Each task is red first.

## 1. States, labels and colour

- [x] 1.1 Red then green: `packages/web/ui/src/controls.styles.test.tsx` compiles the Tailwind CSS of the apps and reads the winning declarations of `Button`, `Input`, `NativeSelect` and `Select` (unit)
- [x] 1.2 Red then green: one label style for `Input`, `NativeSelect`, `FormItem` and the `RadioGroup` legend (unit)
- [x] 1.3 Red then green: `packages/web/ui/src/disabled-colour.test.ts`; the class maps and the apps move information to the secondary text colour (unit)

## 2. Money

- [x] 2.1 `formatMoney` of the contract package in every app and in `ui`; `format.ts` of `ui`, the hand-made formatters and their tests go (unit)
- [x] 2.2 The e2e literals that read the old form (e2e)

## 3. Components

- [ ] 3.1 `ConfirmDialog` with tests, axe check and state page entry (component)
- [ ] 3.2 `RefundQuote` from the quote view model (component)
- [ ] 3.3 `Textarea`, `ReasonField` (component)
- [ ] 3.4 `MoneyField` (component)
- [ ] 3.5 `FileUpload` (component)
- [ ] 3.6 `focusFirstError` and `useLeaveGuard` move from seller into `ui` (unit)
- [ ] 3.7 `Toast`: success only, at least 5 s, stops on hover and focus (component)

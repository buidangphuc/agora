## ADDED Requirements

### Requirement: A control shows its state in the compiled CSS

A disabled or loading `Button` SHALL be faded and keep its resting look under the pointer in every variant. An invalid `Input`, `NativeSelect` or `Select` MUST have a red border, also when it is disabled. No two classes of a control SHALL set the same property for one state.

#### Scenario: Controls: Disabled button
- **WHEN** a `Button` of any variant is disabled or loading and the pointer is over it
- **THEN** its opacity is one half and its colours are those of the resting button
- **VERIFIED BY**: `packages/web/ui/src/controls.styles.test.tsx` `is faded and loses its hover in every variant`

#### Scenario: Controls: Invalid field
- **WHEN** an `Input`, `NativeSelect` or `Select` has an error text
- **THEN** its border colour is the danger colour
- **VERIFIED BY**: `packages/web/ui/src/controls.styles.test.tsx` `gives a field a red border only when it is invalid`

### Requirement: Labels and information are readable

The labels of `Input`, `NativeSelect`, `FormItem` and a `RadioGroup` legend SHALL have one style of 14 px semibold. Text that carries information MUST NOT use the disabled text colour.

#### Scenario: Readable text: One label style
- **WHEN** the four kinds of label are drawn
- **THEN** each has the same size and weight
- **VERIFIED BY**: `packages/web/ui/src/controls.styles.test.tsx` `is shared by Input, NativeSelect, FormItem and the Radio legend`

#### Scenario: Readable text: Disabled colour is rejected for information
- **WHEN** a class map or an app screen is read
- **THEN** the disabled text colour stands only on disabled controls, icons and decoration, and any other use fails the test
- **VERIFIED BY**: `packages/web/ui/src/disabled-colour.test.ts` `is used by the class maps only for disabled and decorative parts`, `is used by the apps only for disabled controls and icons`

### Requirement: Money has one form

Every app and shared component SHALL write an amount of money with `formatMoney` of the contract package, as `100.000đ`. A second money formatter MUST NOT exist.

#### Scenario: Money: One form
- **WHEN** a price is drawn by a shared component
- **THEN** it reads `100.000đ`
- **VERIFIED BY**: `packages/web/contract/src/views/money.test.ts` `writes money and xu in one way`

#### Scenario: Money: A missing or invalid amount
- **WHEN** a component gets no amount
- **THEN** it draws no amount in place of a zero
- **VERIFIED BY**: `packages/web/contract/src/views/money.test.ts` `draws no amount in place of a zero`

### Requirement: A risky action is confirmed in one dialog

`ConfirmDialog` SHALL show a title, the consequence, facts, a confirm text that names the action and "Hủy". It MUST be locked while it runs, call the action once, stay open with the error and the input after a failure or a throw, close after a success and give the focus back.

#### Scenario: Confirm dialog: Success
- **WHEN** the confirm button is clicked twice and the action succeeds
- **THEN** the action runs once, the dialog closes and the focus returns to the opener
- **VERIFIED BY**: `packages/web/ui/src/adapters/ConfirmDialog.test.tsx` `runs once, closes and gives the focus back`

#### Scenario: Confirm dialog: Failure
- **WHEN** the action answers with an error or throws
- **THEN** the dialog stays open with the input and shows the error, for a throw "Chưa nhận được kết quả. Vui lòng thử lại."
- **VERIFIED BY**: `packages/web/ui/src/adapters/ConfirmDialog.test.tsx` `stays open with the input after a failure or a throw`

### Requirement: A refund reads the same for seller and staff

`RefundQuote` SHALL show the goods, the shipping part, the voucher taken back, the total and who pays, from the quote view model. A part that the quote does not hold MUST NOT be shown as zero.

#### Scenario: Refund quote: All parts
- **WHEN** a quote with a shipping part and a voucher part is drawn
- **THEN** all lines and the total are shown
- **VERIFIED BY**: `packages/web/ui/src/adapters/RefundQuote.test.tsx` `shows every part of the refund`

#### Scenario: Refund quote: A missing part
- **WHEN** a quote has no shipping part
- **THEN** no shipping line is drawn
- **VERIFIED BY**: `packages/web/ui/src/adapters/RefundQuote.test.tsx` `draws no line for a missing part`

### Requirement: Entry fields for long text, money, files and reasons

`Textarea` SHALL have a label, help, error, counter and limit. `MoneyField` MUST show thousands separators while typing, keep the caret, read the amount back and submit a whole number. `FileUpload` SHALL take one or more files with a limit, progress, preview, retry and one text for a failed upload. `ReasonField` MUST require a note for `OTHER`. A component limit is help only; the service checks it again.

#### Scenario: Entry fields: Money
- **WHEN** a user types 1500000 and edits a digit in the middle
- **THEN** the field reads `1.500.000` with the caret at the edit and submits a whole number
- **VERIFIED BY**: `packages/web/ui/src/adapters/MoneyField.test.tsx` `keeps the caret and submits a whole number`

#### Scenario: Entry fields: Pasted or dropped money
- **WHEN** an amount with decimals is pasted or dropped, also over part of the amount
- **THEN** only the inserted text loses its decimals and replaces the selection
- **VERIFIED BY**: `packages/web/ui/src/adapters/MoneyField.test.tsx` `normalises only the pasted text when part of the amount is replaced`, `takes a dropped amount without its decimals`

#### Scenario: Entry fields: Money that is not an amount
- **WHEN** a text with a minus sign, letters or more than 15 digits is inserted
- **THEN** the field keeps its old amount
- **VERIFIED BY**: `packages/web/ui/src/adapters/MoneyField.test.tsx` `keeps the old amount when %s is pasted or dropped`

#### Scenario: Entry fields: A replacement that is not uploaded
- **WHEN** a field that holds one file gets a file that is refused or whose upload fails
- **THEN** the held file and its key stay until a new upload succeeds
- **VERIFIED BY**: `packages/web/ui/src/adapters/FileUpload.test.tsx` `keeps the stored file when the new one is refused or fails`

#### Scenario: Entry fields: A failed upload
- **WHEN** a file is too large or its upload fails
- **THEN** the error is shown and the failed upload can be tried again
- **VERIFIED BY**: `packages/web/ui/src/adapters/FileUpload.test.tsx` `refuses a large file and retries a failed one`

#### Scenario: Entry fields: Other reason without a note
- **WHEN** `OTHER` is chosen and the note is empty
- **THEN** the note is required and the form is invalid
- **VERIFIED BY**: `packages/web/ui/src/adapters/ReasonField.test.tsx` `requires a note for OTHER`

#### Scenario: Entry fields: Long text
- **WHEN** a text reaches its limit
- **THEN** the counter shows the limit and no further character is accepted, counted in characters and after a composition ends
- **VERIFIED BY**: `packages/web/ui/src/adapters/Textarea.test.tsx` `counts and stops at the limit`

#### Scenario: Entry fields: The admin forms use the shared select and text area
- **WHEN** staff open the batch form, the labelling screen or the review filter
- **THEN** each select and text area is the shared component, with its label
- **VERIFIED BY**: `packages/web/contract/src/views/no-raw-controls.test.ts` `is the shared component`

### Requirement: Forms protect the input of the user

`focusFirstError` SHALL put the focus on the first invalid field of a form. `useLeaveGuard` MUST ask before unsaved work is left. Both SHALL be offered by the shared library.

#### Scenario: Forms: First invalid field
- **WHEN** a form with two invalid fields is refused
- **THEN** the focus is on the first one
- **VERIFIED BY**: `packages/web/ui/src/adapters/focusFirstError.test.tsx` `focuses the first invalid field`

### Requirement: A toast stays long enough and a dialog error is not a toast

A `Toast` SHALL stay at least 5 seconds and stop its time on hover and focus. `ConfirmDialog` MUST keep an error in the dialog and MUST NOT show a toast for it.

#### Scenario: Toast: Time
- **WHEN** a toast is shown with a shorter time, or the pointer or the focus is on it
- **THEN** it stays at least 5 seconds, and its time stops while it is used
- **VERIFIED BY**: `packages/web/ui/src/adapters/ToastProvider.test.tsx` `stays at least 5 s and stops on hover and focus`

#### Scenario: Toast: An error is not a toast
- **WHEN** the action of a `ConfirmDialog` answers with an error or throws
- **THEN** the error is shown in the dialog and no toast appears
- **VERIFIED BY**: `packages/web/ui/src/adapters/ConfirmDialog.test.tsx` `stays open with the input after a failure or a throw`

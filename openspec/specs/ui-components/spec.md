# ui-components Specification

## Purpose
Defines the core UI component set of `buyer` (`src/components/ui/`, which re-exports the shared facades of
`@fe-platform/ui/adapters`), modelled on Ant Design's
component groups and states and implemented on the agora design tokens, so every screen composes the same
building blocks with the same behaviour.

## Requirements

### Requirement: Interactive components share one state contract

Every interactive component (Button, Input, Select, Checkbox, Radio, QuantityPicker, Rate input, Tabs,
Pagination, Tag when closable, Breadcrumb links) SHALL implement: default; hover (150–200ms transition);
active (`active:scale-95` for buttons, darker fill); focus-visible (2px ring using the `focus-ring` alias,
visible only for keyboard focus); disabled (native `disabled` where the element supports it, plus
`aria-disabled="true"`, no pointer events, 50% opacity); and, where an action can be pending, loading
(`isLoading` prop, spinner, width preserved, activation blocked, `aria-busy="true"`).

#### Scenario: A loading button keeps its width and blocks clicks

- **WHEN** a `Button` labelled "Thêm vào giỏ" is rendered with `isLoading` after being rendered without it
- **THEN** its rendered width is unchanged, it shows a spinner, `aria-busy` is `true`, and a click does not
  call `onClick`
- **VERIFIED BY**: `packages/web/ui/src/adapters/Button.test.tsx` `a loading button shows a spinner, keeps its label and blocks clicks`, `packages/web/ui/src/adapters/Button.test.tsx` `a loading submit button does not submit its form`, `packages/web/ui/src/ui.test.tsx` `keeps the label in layout under the spinner so the width does not change`

#### Scenario: Disabled is announced and inert

- **WHEN** any interactive component is rendered with `disabled`
- **THEN** it carries `aria-disabled="true"`, is skipped or inert for clicks, and keyboard activation does
  nothing
- **VERIFIED BY**: `packages/web/ui/src/adapters/Button.test.tsx` `disabled is announced, inert for clicks and for the keyboard`

#### Scenario: Focus ring shows for keyboard users only

- **WHEN** a user tabs to a `Button` on the `/dev/ui` catalogue
- **THEN** a visible 2px focus ring is drawn; when the same button is clicked with a mouse, no ring is drawn
- **VERIFIED BY**: `packages/web/ui/src/adapters/Button.test.tsx` `uses a keyboard-only focus ring, never a bare focus: ring`

### Requirement: Data components define empty, error and loading states

Data-display components that take collections or async content (Table, Timeline, Descriptions, Statistic,
Card with `loading`, Image) SHALL render: a `Skeleton` of the same footprint while loading, an `Empty`
(illustration, description, optional action) when the collection is empty, and an inline `Alert` with a
retry action when given an error.

#### Scenario: An empty table shows Empty, not a blank area

- **WHEN** a `Table` is rendered with `dataSource=[]`
- **THEN** it renders the column headers and an `Empty` block with the configured description
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `an empty table shows the headers and an Empty block, not a blank area`

#### Scenario: A loading statistic does not shift layout

- **WHEN** a `Statistic` switches from `loading` to a value
- **THEN** the element's bounding box height is unchanged
- **VERIFIED BY**: `packages/web/ui/src/adapters/Statistic.test.tsx` `a loading statistic keeps the same fixed-height rows as the loaded one`

### Requirement: The existing primitives meet the contract

`Button`, `Input`, `Badge`, `Card`, `Modal`, `PriceTag`, `Result`, `Descriptions`, `Statistic`, `Stepper`
and `Tabs` SHALL keep their current public props (additive changes only) and SHALL meet the shared state
contract, use only Tier 2/3 tokens, and meet these a11y rules: `Modal` has `role="dialog"`,
`aria-modal="true"`, `aria-labelledby` its title, traps focus, closes on Escape and returns focus to the
trigger; `Tabs` uses `role="tablist"`/`tab`/`tabpanel` with arrow-key navigation; `Input` links its label
and error via `htmlFor` and `aria-describedby` and sets `aria-invalid` on error; `Stepper` marks the current
step with `aria-current="step"`. `Tabs` SHALL also offer a link variant (`hrefFor(id)`, server-compatible) for
tab state held in URL searchParams, rendered as a navigation list with `aria-current="page"`.

#### Scenario: Modal traps focus and restores it

- **WHEN** a user opens a `Modal` from a button, presses Tab repeatedly, then presses Escape
- **THEN** focus cycles inside the dialog only, the dialog closes on Escape, and focus returns to the
  opening button
- **VERIFIED BY**: `packages/web/ui/src/adapters/Modal.test.tsx` `traps focus, closes on Escape and returns focus to the opener`

#### Scenario: Tabs are keyboard navigable

- **WHEN** focus is on the first tab and the user presses ArrowRight
- **THEN** the second tab becomes selected and its panel is shown
- **VERIFIED BY**: `packages/web/ui/src/adapters/Tabs.test.tsx` `ArrowRight selects the next tab and shows its panel`

#### Scenario: Link tabs keep their state in the URL without client JavaScript

- **WHEN** `Tabs` is rendered in a server component with `hrefFor=(id)=>"/account/orders?status="+id` and
  `activeId="shipping"`
- **THEN** each tab is a link to its `hrefFor` URL, the `shipping` tab carries `aria-current="page"`, and
  the browser back button restores the previous tab

#### Scenario: Input errors are announced

- **WHEN** an `Input` with label "Email" is rendered with `error="Email không hợp lệ"`
- **THEN** the input has `aria-invalid="true"` and its accessible description contains the error text
- **VERIFIED BY**: `packages/web/ui/src/adapters/Input.test.tsx` `an error is announced: aria-invalid plus an accessible description`

### Requirement: Missing core components are provided

The component set SHALL include, each exported from `src/components/ui/index.ts`: `Breadcrumb`,
`Pagination` (URL-driven via `hrefFor(page)` so it works in server components), `FormItem`, `Select`
(native select styling), `Checkbox`, `Radio`/`RadioGroup`, `QuantityPicker` (min, max, step; buttons disable
at bounds), `Rate`, `Tag` (colour presets from aliases, optional close), `Table`, `Timeline`, `Skeleton`
(text, avatar, image, card presets), `Empty`, `Avatar`, `Image` (required `aspect` prop, fallback on error,
`loading="lazy"` by default), `Alert` (info/success/warning/error, optional action), `Spin`, `Drawer`
(same dialog a11y as Modal) and `Progress` (line, with `aria-valuenow`).

#### Scenario: QuantityPicker respects its bounds

- **WHEN** a `QuantityPicker` with `min=1 max=3` shows 3
- **THEN** the increment button is disabled, typing 5 clamps to 3, and the decrement button stays enabled
- **VERIFIED BY**: `packages/web/ui/src/adapters/QuantityPicker.test.tsx` `respects its bounds: increment disabled at max, typing clamps, decrement stays enabled`

#### Scenario: Pagination works without client JavaScript

- **WHEN** `Pagination` is rendered in a server component with `current=2 total=50 pageSize=10` and
  `hrefFor=(p)=>"/search?page="+p`
- **THEN** it renders links to pages 1–5 with page 2 marked `aria-current="page"`
- **VERIFIED BY**: `packages/web/ui/src/adapters/Pagination.test.tsx` `renders links to pages 1-5 with page 2 current`

#### Scenario: Image reserves its box and falls back

- **WHEN** an `Image` with `aspect="square"` is rendered with a URL that fails to load
- **THEN** its box is square before and after the failure and the fallback placeholder is shown
- **VERIFIED BY**: `packages/web/ui/src/adapters/Image.test.tsx` `the box is square before and after a failed load and the fallback shows`

### Requirement: A dev catalogue renders every component in every state

`/dev/ui` SHALL render every exported component in each of its states, SHALL be available only when
`NODE_ENV !== "production"`, and SHALL be the fixture used for visual review.

#### Scenario: The catalogue is not shipped to production

- **WHEN** the production build is requested at `/dev/ui`
- **THEN** it returns 404
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/dev/ui/page.test.tsx` `is a 404 in production`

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

### Requirement: A page keeps its server markup while parts of it arrive

The `react-dom` that each app builds with SHALL hydrate an element whose child is not yet read without reporting a mismatch and without drawing the server markup again.

#### Scenario: The child of an element arrives after hydration started

- **WHEN** an element is hydrated and its child is read only after the first attempt
- **THEN** no hydration error is reported and the element of the server stays
- **VERIFIED BY**: `packages/web/scripts/patch-hydration.test.mjs` `%s keeps the server DOM when the child of an element arrives late`

### Requirement: The actions of a table row stay in view

From `lg` on, the action column of a `Table` SHALL stay at the right edge of the table while the other columns scroll under it. A column is the action column when it is marked so or has the key `actions`.

#### Scenario: A wide table on a screen

- **WHEN** a table has an action column
- **THEN** its header and its cells are held at the right edge from `lg` on, with a line at its left edge, and a column that is not the action column is not
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a column %s stays at the right edge of a wide screen`

### Requirement: A stacked row shows no empty cell

In a stacked `Table`, a cell with no content SHALL NOT be shown on a phone, so a label does not stand without a value.

#### Scenario: A column that has nothing for a row

- **WHEN** a row of a stacked table has no content in a column
- **THEN** that cell and its label are not shown below `md`
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a stacked row leaves out the cell that has nothing to show`

### Requirement: Visible text has one spelling of oa, oe and uy

An open syllable with oa, oe or uy SHALL carry its tone mark on the first vowel ("Xóa", "khóa", "tùy", "Hủy"). `fe-checks ui` SHALL reject the other spelling.

#### Scenario: The other spelling

- **WHEN** a source file of an app writes the mark on the second vowel of such a syllable
- **THEN** the check rejects it and names the file and the line
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

### Requirement: The shell gives a work page its padding

A page of admin SHALL NOT add side or top padding of its own to that of its shell.

#### Scenario: The pages of admin

- **WHEN** the pages and views of admin are read
- **THEN** a page with padding of its own is not accepted
- **VERIFIED BY**: `apps/admin/src/app/pageHeaders.test.ts` `leaves the side and top padding of a page to the shell`

### Requirement: A number of the shipping overview is one card

The overview of shipping SHALL draw one card for each number.

#### Scenario: The overview

- **WHEN** the overview has its numbers
- **THEN** each link holds one card, without a second card inside it
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `draws one card for each number`

## ADDED Requirements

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

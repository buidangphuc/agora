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
- **THEN** its header and its cells are held at the right edge from `lg` on, and no other column is
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a column %s stays at the right edge of a wide screen`

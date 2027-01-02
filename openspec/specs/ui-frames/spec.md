# ui-frames Specification

## Purpose
Defines the shared frames and lists of the four apps: navigation, page header, filters, pagination, state tags, error state and the card of a refund or return.

## Requirements

### Requirement: Floating layers follow one scale

The tokens SHALL hold one scale of layers, in this order from below: content, sticky, bar, floating, notice, overlay, toast. The platform preset and the app Tailwind config SHALL offer each as a `z-` utility. Dialog, drawer and toast of the shared package SHALL use it.

#### Scenario: An overlay lies over a bar and a toast over an overlay

- **WHEN** the classes of the layers are compiled
- **THEN** each layer is higher than the one before it, and dialog and drawer use `overlay` and the toast uses `toast`, so that it is never below an overlay
- **VERIFIED BY**: `packages/web/tokens/src/tokens.test.mjs` `orders the floating layers from content to toast`

### Requirement: The bottom bar keeps the page clear

`BottomBar` SHALL be fixed at the bottom below `lg`, keep the safe area, offer a summary, a reason and one main action, and publish its height as `--bottom-bar-height` on the root, so that content and other floating parts stay clear of it. It SHALL remove the variable when it goes.

#### Scenario: The height of the bar is published

- **WHEN** a bar of 96 px is drawn and later removed
- **THEN** the root holds `--bottom-bar-height: 96px` while it is drawn and does not keep it after
- **VERIFIED BY**: `packages/web/ui/src/adapters/BottomBar.test.tsx` `publishes its height on the root while it is drawn`

#### Scenario: The reason stands above the action

- **WHEN** a bar has a reason and a disabled action
- **THEN** the reason is shown before the action as a status
- **VERIFIED BY**: `packages/web/ui/src/adapters/BottomBar.test.tsx` `shows the reason before the action`

### Requirement: The work apps share one navigation

`WorkNav` SHALL draw named groups of links from data, mark the link of the longest matching path with `aria-current="page"`, keep its folded state in a cookie that the server reads, and offer the same links in a drawer on a phone. A folded link SHALL keep its name and its icon, with its count on the corner of the icon. A count SHALL say what it counts when the item has words for it. A folded menu SHALL draw the footer that the caller gives for that state.

#### Scenario: The longest matching path is current

- **WHEN** the address is `/admin/payouts/7` and there are links to `/admin` and `/admin/payouts`
- **THEN** only the link to `/admin/payouts` is the current page, and the link to `/admin` is not
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `marks only the link of the longest matching path`

#### Scenario: The folded state survives a reload

- **WHEN** staff fold the menu
- **THEN** the cookie `work_nav_folded` is `1`, every link keeps its name, and a server that reads the cookie draws it folded
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `folds, keeps the names and writes the cookie`, `packages/web/ui/src/adapters/WorkNav.test.tsx` `the server draws it folded from the cookie value`

#### Scenario: A folded link with a count keeps its icon

- **WHEN** a folded link has a count
- **THEN** the icon does not shrink and the count lies on its corner
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `a folded link with a count keeps its icon, with the count on its corner`

#### Scenario: A count says what it counts

- **WHEN** an item has a count and words for it
- **THEN** the name of the link holds the label, the count and the words
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `a count says what it counts`

#### Scenario: A folded menu keeps its footer

- **WHEN** the caller gives a footer and a folded footer
- **THEN** the folded menu draws the folded one and the open menu the other
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `draws the folded footer when folded and the footer when open`

#### Scenario: A phone opens the menu in a drawer

- **WHEN** a user opens the menu on a phone and follows a link
- **THEN** the drawer shows the same groups and closes
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `opens the same groups in a drawer and closes it on a link`

### Requirement: Pages have one header

`PageHeader` SHALL draw one `h1`, 24 px in a work app and 24 px growing to 30 px on desktop in the buyer app, with an optional description, actions and a back link.

#### Scenario: The title size follows the app

- **WHEN** a header is drawn for a work app and for the buyer app
- **THEN** the buyer title grows on desktop and the work title does not
- **VERIFIED BY**: `packages/web/ui/src/adapters/PageHeader.test.tsx` `the title is 24 px, and 30 px on desktop for the buyer only`

### Requirement: The chosen filter is visible and can be cleared

`FilterBar` SHALL mark the chosen filter visibly and with `aria-current` on a link or `aria-pressed` on a button, and SHALL offer "Xóa lọc" when the caller gives a way to clear.

#### Scenario: A filter kept in the URL is current

- **WHEN** a bar of links has one chosen filter and a clear address
- **THEN** only that link has `aria-current="true"` and "Xóa lọc" leads to the clear address
- **VERIFIED BY**: `packages/web/ui/src/adapters/FilterBar.test.tsx` `marks the chosen link and offers to clear`

#### Scenario: A filter kept in the page is pressed

- **WHEN** a bar of buttons is used
- **THEN** only the chosen button is pressed and a click reports its id
- **VERIFIED BY**: `packages/web/ui/src/adapters/FilterBar.test.tsx` `presses the chosen button and reports a click`

#### Scenario: Nothing to clear

- **WHEN** a bar is drawn without a way to clear
- **THEN** it offers no "Xóa lọc"
- **VERIFIED BY**: `packages/web/ui/src/adapters/FilterBar.test.tsx` `offers no clearing when nothing can be cleared`

### Requirement: Icons come from one fixed list

`Icon` SHALL draw a `lucide-react` icon named in a fixed list, in one of three sizes, hidden from a screen reader unless it has a label.

#### Scenario: An icon without a label is decoration

- **WHEN** an icon is drawn with and without a label
- **THEN** only the labelled one is an image with that name
- **VERIFIED BY**: `packages/web/ui/src/adapters/Icon.test.tsx` `is hidden without a label and named with one`

### Requirement: A state has one tone

`StatusTag` SHALL take the words of a contract view model and a meaning, and SHALL have one tone for each meaning: waiting, running, done, refused and stopped.

#### Scenario: Two states of one meaning look alike

- **WHEN** two different states mean waiting
- **THEN** both tags have the same tone, which a refused state does not share
- **VERIFIED BY**: `packages/web/ui/src/adapters/StatusTag.test.tsx` `one meaning has one tone`

### Requirement: A failed read looks the same everywhere

`ErrorState` SHALL show the words, a retry and the request id when there is one. `DataState` SHALL end in it.

#### Scenario: A failed read offers a retry

- **WHEN** a read fails with a request id
- **THEN** the words, the id and a retry are shown, and the retry runs the read again
- **VERIFIED BY**: `packages/web/ui/src/adapters/ErrorState.test.tsx` `shows the words, the request id and a retry`

### Requirement: Cursor lists page both ways

`Pagination` SHALL have a cursor mode with "Trang đầu", "Trang trước", "Trang sau" and the page number. The way back SHALL be kept in the URL as a stack of cursors with a limit, so that the back button of the browser works.

#### Scenario: The previous page is the one before in the stack

- **WHEN** a user pages forward twice and then back
- **THEN** the first step back opens the second page and "Trang đầu" opens the list without a cursor
- **VERIFIED BY**: `packages/web/ui/src/adapters/cursorStack.test.ts` `the way back follows the stack of cursors`

#### Scenario: The stack has a limit

- **WHEN** more pages are opened than the limit holds
- **THEN** the oldest cursor is dropped and "Trang đầu" still works
- **VERIFIED BY**: `packages/web/ui/src/adapters/cursorStack.test.ts` `drops the oldest cursor at the limit`

### Requirement: A row is a block on a phone

A `Table` with `stack` SHALL show each row as a block below `md`, with the header names as labels and the action at the end at full width. The loading, empty and error states SHALL fill the width, every column SHALL be shown whatever `hideBelow` says, and the table SHALL state its roles. Other tables SHALL keep their scroll wrapper.

#### Scenario: A stacked row carries its labels

- **WHEN** a stacked table is drawn
- **THEN** each cell holds the name of its column and the action cell is full width, and a table without `stack` has no such labels
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a stacked row labels its cells and ends with the action`

#### Scenario: The states of a stacked table fill the width

- **WHEN** a stacked table is loading, empty or failed
- **THEN** its rows and cells are blocks like the data rows
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a stacked %s state fills the width`

#### Scenario: A stacked table hides no column

- **WHEN** a stacked table has a column with `hideBelow`
- **THEN** the head and the rows both show it
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a stacked table shows every column, in the head and in the rows`

#### Scenario: A stacked table keeps its meaning for a screen reader

- **WHEN** a stacked table is drawn
- **THEN** the table, its groups, rows, headers and cells state their roles
- **VERIFIED BY**: `packages/web/ui/src/adapters/Table.test.tsx` `a stacked table states its roles, because its display changes`

### Requirement: The undo card speaks to its reader

`UndoCard` SHALL choose badge and tone by the reader (buyer, seller, staff) and SHALL show since when the current state holds. For a refund that waits for its booking, a transfer that failed and a refused booking, staff SHALL read the name of the staff queue, and the last two SHALL have the danger tone for them. The staff refund table of the admin app SHALL show the same badge.

#### Scenario: Staff read their own badge

- **WHEN** the same undo is drawn for a buyer and for staff
- **THEN** the badge of staff agrees with the sentence for staff and the buyer does not read it, and both show the time of the state
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `the badge follows the reader and the state has its time`

### Requirement: The catalogue lists what the apps import

The generated catalogue SHALL list the adapters beside the root components.

#### Scenario: A facade is found by its name

- **WHEN** the catalogue is generated
- **THEN** it holds `Modal`, `FormItem` and `UndoCard` with their props, so that no facade is missing
- **VERIFIED BY**: `packages/web/scripts/catalog.test.mjs` `lists the adapters with their props`

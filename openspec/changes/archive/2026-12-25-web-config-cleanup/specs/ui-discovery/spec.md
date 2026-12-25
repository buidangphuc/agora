## MODIFIED Requirements

### Requirement: Search bar suggests, submits and degrades

`SearchBar` SHALL submit to `/search?q=<term>` on Enter or button, SHALL debounce suggestion requests to
`/api/suggest` by 200ms, SHALL support keyboard navigation of suggestions (ArrowUp/ArrowDown/Enter/Escape)
with `role="combobox"`/`listbox`, and SHALL show trending keywords when the input is empty and focused. A
failed suggestion request SHALL hide suggestions without an error toast. An empty submit SHALL NOT navigate.
When the gateway call fails, `/api/suggest` SHALL answer 502 and log the kind of the error without the typed query.

#### Scenario: Submit navigates to search

- **WHEN** a visitor types "ao khoac" and presses Enter
- **THEN** the browser navigates to `/search?q=ao%20khoac`
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `submits the typed query to /search?q=`

#### Scenario: Empty submit is ignored

- **WHEN** the input is empty and the visitor presses Enter
- **THEN** no navigation happens
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `ignores an empty submit`

#### Scenario: Suggestion failure is silent

- **WHEN** `/api/suggest` returns an error
- **THEN** the suggestion list is hidden and the input keeps working
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `hides suggestions silently when the request fails`

#### Scenario: Keyboard selects a suggestion

- **WHEN** suggestions are open and the visitor presses ArrowDown then Enter
- **THEN** the first suggestion is submitted as the query
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `selects the first suggestion with ArrowDown then Enter`

#### Scenario: A failed suggestion call is visible to operators

- **WHEN** the gateway call behind `/api/suggest?q=ao` fails
- **THEN** the route answers 502 with an empty list and logs the kind of the error, and the log line does not hold the query
- **VERIFIED BY**: `apps/buyer/src/app/api/suggest/route.test.ts` `answers 502 and logs the kind of the error without the query`

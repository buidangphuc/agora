## ADDED Requirements

### Requirement: The menu is a side navigation with named groups

The admin app SHALL draw its menu with the shared side navigation, with each area as a visible named group, and SHALL mark the link of the longest matching path with `aria-current="page"`. The menu SHALL fold, and the server SHALL draw it folded when the cookie says so. The name of the person and the logout SHALL stay in the menu.

#### Scenario: Admin frames: The menu names its groups and marks the page
- **WHEN** the owner opens `/admin/payouts/refunds`
- **THEN** each area is a named group, and only "Hoàn tiền" is the current page
- **VERIFIED BY**: `apps/admin/src/components/shell/AdminShell.test.tsx` `groups the menu under visible names`; `apps/admin/src/components/shell/AdminShell.test.tsx` `marks only the longest matching page as current`

#### Scenario: Admin frames: The folded menu stays folded
- **WHEN** a person who folded the menu opens a page
- **THEN** the server draws it folded, with the logout
- **VERIFIED BY**: `apps/admin/src/components/shell/AdminShell.test.tsx` `draws the menu folded when the cookie says so`

#### Scenario: Admin frames: A page without its permission is not offered
- **WHEN** a member holds `voucher.view` only
- **THEN** the menu shows "Voucher sàn" and no other link or group
- **VERIFIED BY**: `apps/admin/src/components/shell/AdminShell.test.tsx` `offers no page without its permission`

### Requirement: Every page has the shared title

Every page below `/admin` and `/label` SHALL draw its title with the shared page header, and the admin app SHALL hold no hand-made `h1`. A page below `/admin` whose read fails SHALL keep its one title.

#### Scenario: Admin frames: Every page has the shared title
- **WHEN** a page of an area draws no shared header
- **THEN** the test fails and names the file
- **VERIFIED BY**: `apps/admin/src/app/pageHeaders.test.ts` `draws the shared page header on every page of the areas`; `apps/admin/src/app/failedReads.test.tsx` `keeps its one title`; `apps/admin/src/app/pageHeaders.test.ts` `leaves no hand-made h1 in the admin app`

## ADDED Requirements

### Requirement: The screens use the shared frames

The app SHALL draw its menu, page headers, filters, rows, pages, states and failed reads with the shared parts of the work apps, and SHALL let staff choose a shop by its name.

#### Scenario: Shipping app: The menu marks the page
- **WHEN** staff open a page from the menu
- **THEN** its link is marked as the current one, also on the page of one parcel
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `marks the page of the menu, also below it`

#### Scenario: Shipping app: The menu stays folded
- **WHEN** a member of staff has folded the menu and loads a page
- **THEN** the server draws it folded and logout stays reachable
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `opens folded when asked and keeps a way out`

#### Scenario: Shipping app: A row is a block on a phone
- **WHEN** staff read a parcel list on a phone
- **THEN** each row is a block with its labels, without sideways scroll
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `stacks each row as a block on a phone`

#### Scenario: Shipping app: The list pages both ways
- **WHEN** staff are past the first page of parcels
- **THEN** the list offers the first, the previous and the next page with the filters kept
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `pages back and to the start`, `apps/shipping/src/features/parcels/screens.test.tsx` `links to the next page`

#### Scenario: Shipping app: The chosen state is marked and filters can be cleared
- **WHEN** staff filter the list
- **THEN** the chosen state is marked, and one link clears every filter and empties the fields
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `marks the chosen state and clears the filters`, `apps/shipping/src/features/parcels/frames.test.tsx` `offers no clearing without a filter`, `apps/shipping/src/features/parcels/frames.test.tsx` `empties the fields when the filters are cleared`

#### Scenario: Shipping app: A shop is chosen by its name
- **WHEN** staff want the parcels of one shop
- **THEN** they follow the name of the shop in a list or on a parcel and type no shop id; without a name the id is shown
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `chooses a shop by its name and types no shop id`, `apps/shipping/src/features/parcels/frames.test.tsx` `names the shop of one parcel and links back to the list`, `apps/shipping/src/lib/shops.test.ts` `asks once per hundred ids, each id once`, `apps/shipping/src/lib/shops.test.ts` `answers no names when the read fails`

#### Scenario: Shipping app: A failed read can be tried again
- **WHEN** a service does not answer a read
- **THEN** the screen offers to read again, and offers nothing after a refusal
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `offers a retry of the failed read on the %s`, `apps/shipping/src/features/parcels/frames.test.tsx` `offers no retry for a refusal`

#### Scenario: Shipping app: A state has one tone
- **WHEN** a parcel state is shown in a list
- **THEN** its tone says waiting, running, done, refused or stopped
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `state %s is %s`

#### Scenario: Shipping app: A page that loads says so
- **WHEN** a page of the app waits for its data
- **THEN** a loading placeholder is shown
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `says that it loads`

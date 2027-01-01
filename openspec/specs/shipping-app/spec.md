# shipping-app Specification

## Purpose
The app for shipping admins: who may enter, the four screens, how a parcel is moved, and the words it shows.

## Requirements

### Requirement: A sign-in of its own

The shipping app SHALL sign staff in with cookies of its own, SHALL require `shipment.view` after a forced password change, and SHALL take no hand-off from another app.

#### Scenario: Shipping app: Sign in keeps cookies of the app
- **WHEN** a member of staff with shipment.view signs in
- **THEN** the shipping cookies are set and the overview opens
- **VERIFIED BY**: `apps/shipping/src/features/auth/actions.test.ts` `keeps its own cookies and opens the overview`

#### Scenario: Shipping app: New password comes first
- **WHEN** a new account with no scope opens a page
- **THEN** it is sent to the forced password change, not to the refusal
- **VERIFIED BY**: `apps/shipping/src/lib/session.test.ts` `asks for the new password before it asks for shipment.view`, `apps/shipping/src/features/auth/actions.test.ts` `works with no scope, clears the flag and opens the overview`

#### Scenario: Shipping app: No permission is refused
- **WHEN** an account without shipment.view opens a page
- **THEN** it reads Không có quyền
- **VERIFIED BY**: `apps/shipping/src/lib/session.test.ts` `turns away an account without shipment.view`, `apps/shipping/src/features/auth/actions.test.ts` `turns away an account without shipment.view`, `e2e/tests/e2e/features/admin/shipping_app.feature` `Shipping app: Only an account that may see parcels gets in`

#### Scenario: Shipping app: Cookies of another app are not read
- **WHEN** a browser holds only the cookie of the admin app
- **THEN** the shipping app treats it as a guest
- **VERIFIED BY**: `apps/shipping/src/lib/session.test.ts` `does not read the cookie of the admin app`, `packages/web/session/src/cross-app.test.ts` `keeps eight distinct cookies when all four apps sign in on localhost`

#### Scenario: Shipping app: No hand off
- **WHEN** a hand-off is started or received for the shipping session
- **THEN** it is refused
- **VERIFIED BY**: `packages/web/session/src/handoff.test.ts` `shipping preset cannot hand off`

#### Scenario: Shipping app: A revoked session can sign in again
- **WHEN** the server refuses a session whose cookie is still usable
- **THEN** the sign-in form is shown and the browser is not sent back to the page
- **VERIFIED BY**: `apps/shipping/src/app/login/revoked.test.ts` `shows the sign-in form instead of going back to the page`, `apps/shipping/src/app/login/revoked.test.ts` `shows the sign-in form although a password change is pending`

#### Scenario: Shipping app: A password change that loses the session
- **WHEN** the session cannot be kept during a forced password change
- **THEN** the cookies are cleared and the sign-in form is shown
- **VERIFIED BY**: `apps/shipping/src/features/auth/actions.test.ts` `shows the form when %s`

### Requirement: The four screens

The app SHALL show the overview, the parcel list, one parcel and the incidents, each with its empty, refused and unavailable state.

#### Scenario: Shipping app: Overview counts per state
- **WHEN** staff open Tổng quan
- **THEN** every state has a number, 0 when the answer has none, and each number opens the filtered list
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `shows a number per state, 0 for a state that is not answered`

#### Scenario: Shipping app: List filters and pages
- **WHEN** staff filter the list by state, province, shop, day or code and open the next page
- **THEN** the request holds the filters with whole days of Viet Nam and the link keeps them
- **VERIFIED BY**: `apps/shipping/src/features/parcels/domain/filters.test.ts` `asks for whole days of Viet Nam, the last one included`, `apps/shipping/src/features/parcels/screens.test.tsx` `links to the next page`

#### Scenario: Shipping app: One parcel with its history
- **WHEN** staff open one parcel
- **THEN** it shows its amounts, provinces and each step with reason, note and actor
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `shows the history and one button per allowed move`

#### Scenario: Shipping app: Incidents
- **WHEN** staff open Sự cố
- **THEN** failed parcels offer only a new delivery or a return, beside stuck, lost and damaged parcels
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `offers a new delivery and a return for failed parcels only`

#### Scenario: Shipping app: A service that does not answer
- **WHEN** the service refuses or does not answer a read
- **THEN** the screen says so and shows no data, and an open move dialog stays
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `shows the %s state`, `apps/shipping/src/features/parcels/screens.test.tsx` `stays on %s when the read fails`

### Requirement: Moves ask and never guess

The app SHALL offer only `allowed_moves`, SHALL ask before every move, SHALL send one request key per parcel and SHALL send an unanswered request again unchanged. Changing a parcel needs `shipment.edit`.

#### Scenario: Shipping app: Only moves that every selected parcel has
- **WHEN** staff select parcels in different states
- **THEN** only the moves that all of them have are offered
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `lists the parcels and offers only the moves that all selected have`

#### Scenario: Shipping app: A final move asks first
- **WHEN** staff choose a final state
- **THEN** a dialog says that it cannot be undone and nothing is sent before the confirmation
- **VERIFIED BY**: `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `asks before a final move and sends nothing until confirmed`

#### Scenario: Shipping app: A retry sends the same request
- **WHEN** a move got no answer and staff try again, also after the page loaded a newer version
- **THEN** the key, state, version, reason and note are those of the first send
- **VERIFIED BY**: `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `sends the same payload again after a call without an answer`, `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `keeps the version of the opening when the page reloads`

#### Scenario: Shipping app: An edited request has a new key
- **WHEN** staff edit the note or the reason after a send
- **THEN** the next send has a new request key
- **VERIFIED BY**: `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `makes a new key when the note is edited after a send`

#### Scenario: Shipping app: A failed delivery has a reason
- **WHEN** staff mark a delivery failed without a reason
- **THEN** nothing is sent until a reason is chosen
- **VERIFIED BY**: `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `wants a reason for a failed delivery`

#### Scenario: Shipping app: A result per parcel
- **WHEN** one of the moved parcels is refused
- **THEN** each parcel reads moved or its refusal
- **VERIFIED BY**: `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `shows a result for each parcel and offers no second send`, `apps/shipping/src/features/parcels/actions.test.ts` `answers one result for each parcel, a refusal included`

#### Scenario: Shipping app: A failed bulk move
- **WHEN** the whole bulk call fails
- **THEN** the screen says that one or some parcels may have moved, also when the call ran out of time, or only to try again when the service is down
- **VERIFIED BY**: `apps/shipping/src/features/parcels/actions.test.ts` `says that some may have moved when the whole call fails`, `apps/shipping/src/features/parcels/actions.test.ts` `says that the service is down without claiming more`, `apps/shipping/src/features/parcels/actions.test.ts` `says that some may have moved when the call runs out of time`, `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `says that some parcels may have moved`, `apps/shipping/src/features/parcels/actions.test.ts` `says that one parcel may have moved when the call runs out of time`, `apps/shipping/src/features/parcels/MoveDialog.test.tsx` `says that one parcel may have moved when no answer came`

#### Scenario: Shipping app: Without shipment edit
- **WHEN** a member of staff has only shipment.view
- **THEN** no control for a move is drawn and the action refuses one
- **VERIFIED BY**: `apps/shipping/src/features/parcels/screens.test.tsx` `has no control without shipment.edit`, `apps/shipping/src/features/parcels/actions.test.ts` `needs shipment.edit`

### Requirement: Words and privacy

Every state, reason, direction and refusal SHALL read from one table per enum, and no parcel code or order id SHALL reach a log or an index.

#### Scenario: Shipping app: Every value has its words
- **WHEN** a value of a parcel enum is shown
- **THEN** it has its own words in Vietnamese and English, and a value of a newer contract reads as unknown
- **VERIFIED BY**: `packages/web/contract/src/views/parcels.test.ts` `has its own %s text for every value of the contract`, `packages/web/contract/src/views/parcels.test.ts` `reads an unknown value in %s`, `apps/shipping/src/features/parcels/screens.test.tsx` `reads a state of a newer contract as unknown`

#### Scenario: Shipping app: No code or search in a log
- **WHEN** a page of one parcel or a search is requested
- **THEN** the access log holds neither the code nor the query
- **VERIFIED BY**: `apps/shipping/src/lib/access-log.test.ts` `never writes a parcel code`, `apps/shipping/src/lib/access-log.test.ts` `never writes the query, which holds the search`

#### Scenario: Shipping app: No search in the return path
- **WHEN** a guest opens a search link
- **THEN** the sign-in return path does not hold the search
- **VERIFIED BY**: `apps/shipping/src/features/parcels/domain/filters.test.ts` `leaves the search out of a return path`

#### Scenario: Shipping app: No index and no referrer
- **WHEN** a page of the app is served
- **THEN** it denies indexing and sends no referrer
- **VERIFIED BY**: `apps/shipping/src/app/titleSuffix.test.ts` `root layout denies indexing (SEO-43)`, `apps/shipping/src/app/referrerMetadata.test.ts` `every page with a screen and the root declare no-referrer`, `apps/shipping/next.config.test.ts` `sends X-Robots-Tag noindex, nofollow on every route`

### Requirement: The parcel page shows where the parcel goes

The page of one parcel SHALL show the receiver and the items from `order`, loaded apart from the parcel, without a cache. The lists SHALL NOT ask for them.

#### Scenario: Shipping app: One parcel shows the receiver and the items

- **WHEN** staff open one parcel
- **THEN** the page asks for the order of the parcel and shows name, phone, address and the items
- **VERIFIED BY**: `apps/shipping/src/app/parcelPage.test.tsx` `asks for the delivery details of the order of the parcel`, `apps/shipping/src/features/parcels/delivery.test.tsx` `shows the receiver and what is in the parcel`

#### Scenario: Shipping app: The parcel works without the address

- **WHEN** the delivery details cannot be read or are slow to answer
- **THEN** the parcel and its moves are sent without waiting for the address, and after a failed read the page says Chưa tải được địa chỉ
- **VERIFIED BY**: `apps/shipping/src/app/parcelPage.test.tsx` `keeps the parcel when the call fails`, `apps/shipping/src/app/parcelPage.test.tsx` `shows the parcel before the address arrives`, `apps/shipping/src/features/parcels/delivery.test.tsx` `keeps the parcel and its moves when the address does not load`

#### Scenario: Shipping app: A receiver who deleted the account

- **WHEN** the answer says that the buyer is erased
- **THEN** the page says so in words and still lists the items
- **VERIFIED BY**: `apps/shipping/src/features/parcels/delivery.test.tsx` `says that the buyer deleted the account`

### Requirement: No real carrier is named

No tracked file SHALL name a real carrier, outside the plans, the archived changes, the lock files, binary files, the check and its test. A name SHALL count when no letter stands directly before or after it, also written joined or with an underscore or a hyphen. Its capitals SHALL NOT count, except in the two Vietnamese names that are made of ordinary words, so that the words for fast delivery in a sentence pass. The check SHALL run for every change. The refusal SHALL name the file and the line.

#### Scenario: Shipping app: A real carrier name is refused
- **WHEN** a tracked file holds the name of a real carrier, also beside a digit or an underscore
- **THEN** the check fails and names the file and the line
- **VERIFIED BY**: `tools/asdlc/tests/test_no_carrier_names.py` `test_no_tracked_file_names_a_real_carrier`, `test_each_name_is_found_with_its_line`, `test_a_name_beside_a_digit_or_a_sign_is_found`, `test_other_spellings_of_a_name_are_found`

#### Scenario: Shipping app: Ordinary words pass
- **WHEN** a sentence speaks of fast delivery in ordinary words
- **THEN** the check passes
- **VERIFIED BY**: `tools/asdlc/tests/test_no_carrier_names.py` `test_ordinary_words_pass`

## ADDED Requirements

### Requirement: A parcel keeps the place it was opened from

The sign-in of a parcel page SHALL keep the list of the parcel, and a parcel opened on the incidents page SHALL lead back there. On a phone the chosen state SHALL stay in view in the scrolling state row, and clearing the filters SHALL be outside that row.

#### Scenario: Shipping app: The sign-in keeps the list of a parcel
- **WHEN** a person signs in on a parcel opened from a filtered list
- **THEN** the return path holds that list
- **VERIFIED BY**: `apps/shipping/src/app/(shipping)/parcels/[code]/page.test.tsx` `keeps the list the parcel was opened from`

#### Scenario: Shipping app: Back to the incidents
- **WHEN** a parcel is opened on the incidents page
- **THEN** its back link leads to the incidents
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `is linked with that place`, `apps/shipping/src/features/parcels/frames.test.tsx` `goes back to the incidents`

#### Scenario: Shipping app: The state row on a phone
- **WHEN** the parcel list is filtered on a phone
- **THEN** the chosen state stays in view and clearing is not scrolled away
- **VERIFIED BY**: `apps/shipping/src/features/parcels/frames.test.tsx` `keeps the clearing outside the scrolling row and the chosen state in view`

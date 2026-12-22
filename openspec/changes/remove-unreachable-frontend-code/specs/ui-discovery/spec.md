## REMOVED Requirements

### Requirement: Flash sale renders only real campaign data

**Reason**: it specified a flash-sale section and a countdown clock that no route ever mounted, so no visitor could reach them.
**Migration**: none for visitors. The part a visitor can see is kept in "Home page shows no flash sale without a campaign source".

## ADDED Requirements

### Requirement: Home page shows no flash sale without a campaign source

The home page SHALL show a flash sale only from real campaign data (listings, a real end time and real sold and stock figures). While no backend source lists a campaign, `FlashSaleBlock` SHALL render nothing.

#### Scenario: No campaign data means no fake countdown or sold bar

- **WHEN** the home page is rendered without a flash-sale campaign from the gateway
- **THEN** no flash-sale heading, no countdown, no "% sold" bar and no discount badge are present
- **VERIFIED BY**: `team-frontend/src/features/home/blocks.test.tsx` `FlashSaleBlock renders nothing without a real campaign source`

## ADDED Requirements

### Requirement: Seller limits the units per buyer of a flash sale

The create form SHALL have an optional field for the units per buyer. The list SHALL show the limit of a campaign that has one.

#### Scenario: Flash buyer limit: The seller form sends the limit
- **WHEN** a seller leaves the limit empty, types 2, or types 0
- **THEN** the form sends 0, sends 2, or shows an inline error and calls nothing
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `sends the limit per buyer, 0 when it is empty, and refuses a limit below 1`

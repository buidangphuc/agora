## ADDED Requirements

### Requirement: The checkout explains the flash-sale limit

When the order service refuses the preview or the order with `FLASH_BUYER_LIMIT`, the checkout SHALL ask the buyer to lower the quantity and name the allowed number when it is known. A refused preview SHALL show this text with a link to the cart, not the error page.

#### Scenario: Flash buyer limit: A refused preview asks for a lower quantity
- **WHEN** the preview is refused with `FLASH_BUYER_LIMIT` and `allowed` 2
- **THEN** the page shows that 2 units are allowed at the flash sale price, a link to the cart, and no order button
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `a preview over the flash sale limit asks for a lower quantity`

#### Scenario: Flash buyer limit: A refused order asks for a lower quantity
- **WHEN** the order is refused with `FLASH_BUYER_LIMIT` without `allowed`
- **THEN** the buyer reads that the quantity is above the limit of the flash sale and is asked to lower it
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `a refusal of the flash sale limit asks for a lower quantity`

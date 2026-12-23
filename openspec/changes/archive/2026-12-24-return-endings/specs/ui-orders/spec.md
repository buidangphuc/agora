## MODIFIED Requirements

### Requirement: OrderStatusBadge is the single status presentation

`OrderStatusBadge` SHALL be a `Tag`-based component used wherever an order or return status is shown
(list rows, detail header, return section). It SHALL map `OrderStatus` (PENDING, PAID, SHIPPED, COMPLETED,
CANCELLED) and `ReturnStatus` (PENDING, APPROVED, REJECTED, REFUNDED, SETTLED_OUTSIDE) to semantic tones from design tokens
(warning, info, success, danger, neutral), render the status text, use no emoji, no arbitrary font sizes
(12px), and not use the brand colour. An unknown status SHALL render a neutral tag with its text.

#### Scenario: Statuses map to tones

- **WHEN** `OrderStatusBadge` is rendered for PENDING, SHIPPED, COMPLETED and CANCELLED orders
- **THEN** it renders warning, info, success and neutral tones respectively with the given label text
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps order statuses to tones`

#### Scenario: Return statuses use the same component

- **WHEN** the return section shows a REFUNDED return and a REJECTED return
- **THEN** both use `OrderStatusBadge` with success and danger tones, and `data-testid="return-status"` is kept
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps return statuses to tones`, `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `lists every return of the order`

#### Scenario: An unknown status does not break the row

- **WHEN** an order arrives with an unrecognised status
- **THEN** a neutral badge with its `statusText` is rendered and the page does not throw
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` › OrderStatusBadge › renders an unknown status as a neutral tag with its text. Not verifiable end to end: the gateway never returns an unrecognised order status, so the state cannot be seeded through the edge.

#### Scenario: Return endings: A return settled outside has its own badge

- **WHEN** `OrderStatusBadge` is rendered for a SETTLED_OUTSIDE return in the buyer app and in the seller app
- **THEN** it shows the success tone with the text `Đã hoàn tiền ngoài hệ thống`, not the neutral tag of an unknown status
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps return statuses to tones`, `apps/seller/src/features/order/OrderStatusBadge.test.tsx` `maps return statuses to tones`

## MODIFIED Requirements

### Requirement: OrderStatusBadge is the single status presentation

`OrderStatusBadge` SHALL be a `Tag`-based component used wherever an order status is shown (list rows, detail header).
The stage of a cancel, a return or a refund SHALL be shown by the badge of the shared card `UndoCard`, test id `undo-badge`,
which owns the tone of a stage. Both badges SHALL map their value, `OrderStatus` (PENDING, PAID, SHIPPED, COMPLETED,
CANCELLED) or `UndoStage`, to semantic tones from design tokens
(warning, info, success, danger, neutral), render the status text (for an order the text of `orderStateText`, which reads "Đã giao" for a SHIPPED order with a delivery time, with the tone of the status; for a stage the short word of `undo-words`), use no emoji, no arbitrary font sizes
(12px), and not use the brand colour. An unknown status or stage SHALL render a neutral tag with its text.

#### Scenario: Statuses map to tones

- **WHEN** `OrderStatusBadge` is rendered for PENDING, SHIPPED, COMPLETED and CANCELLED orders
- **THEN** it renders warning, info, success and neutral tones respectively with the given label text
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps order statuses to tones`

#### Scenario: Return statuses use the same component

- **WHEN** the returns tab shows a refund whose money arrived and a rejected return
- **THEN** both are drawn by the badge of `UndoCard` with success and danger tones and the test id `undo-badge`, which replaces `return-status`
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `tones the badge of every stage`, `apps/buyer/src/features/order/UndoSection.test.tsx` `draws every stage for the buyer`

#### Scenario: An unknown status does not break the row

- **WHEN** an order arrives with an unrecognised status
- **THEN** a neutral badge with the words of an unknown status is rendered and the page does not throw
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` › OrderStatusBadge › renders an unknown status as a neutral tag with its text. Not verifiable end to end: the gateway never returns an unrecognised order status, so the state cannot be seeded through the edge.

#### Scenario: Return endings: A return settled outside has its own badge

- **WHEN** `UndoCard` is rendered for the buyer and for the seller for a cash refund that the buyer confirmed
- **THEN** its badge shows the success tone with the text `Đã xong`, not the neutral tag of an unknown stage
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `tones the badge of every stage`

#### Scenario: A delivered order reads Đã giao

- **WHEN** the list and the detail show a SHIPPED order with a delivery time and one without
- **THEN** the badge of the first reads "Đã giao" and of the second "Đang giao hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `the badge reads Đã giao after delivery`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `the badge reads Đã giao after delivery`

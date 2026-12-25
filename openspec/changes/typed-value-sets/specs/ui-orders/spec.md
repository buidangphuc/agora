## MODIFIED Requirements

### Requirement: OrderTimeline renders checkpoints and the saga failure checkpoint

`OrderTimeline` SHALL be built on `Timeline` (vertical). Source precedence is: shipment checkpoints (newest
first, the first marked current), else saga steps, else `Empty` ("Chưa có thông tin vận chuyển cho đơn hàng
này."). A shipment header SHALL show carrier, tracking code and shipment status. In the saga view a step with
status SUCCESS SHALL render as success, PENDING as pending, SKIPPED or an unknown status as neutral, and COMPENSATED as the **failure
checkpoint**: an error item showing the Vietnamese title of the step kind, detail and timestamp with `data-testid="timeline-failure"`,
plus an `Alert type="error"` above the timeline with the recovery action "Mua lại". The existing testids
`order-timeline`, `timeline-checkpoint`, `timeline-saga`, `timeline-saga-step`, `timeline-empty` SHALL be
kept. The component SHALL be server-compatible (no `"use client"`) and be wrapped in `Suspense` with a
`Skeleton` fallback of the same footprint.

#### Scenario: Shipment checkpoints are listed newest first

- **WHEN** an order has a shipment with several checkpoints
- **THEN** one `timeline-checkpoint` item per checkpoint is shown, newest first, the newest marked current, with
  carrier and tracking code in the header
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderTimeline.test.tsx` › OrderTimeline › lists checkpoints newest first and marks the newest as current. Not verifiable end to end: CreateShipment yields exactly one checkpoint and no RPC adds more, so a shipment with several checkpoints cannot be seeded through the edge (the test uses two checkpoints).

#### Scenario: A failed saga step is surfaced as the failure checkpoint

- **WHEN** an order has no shipment and its saga steps are order SUCCESS, stock SUCCESS, payment SKIPPED,
  compensation COMPENSATED
- **THEN** the compensated step renders as an error item with
  `data-testid="timeline-failure"` showing its detail, and an error `Alert` with a "Mua lại" action is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `surfaces a failed saga as the failure checkpoint with a recovery action`

#### Scenario: A pending saga step is distinguished from failure

- **WHEN** the saga steps are order SUCCESS and payment PENDING
- **THEN** the payment step renders as pending, no `timeline-failure` item exists, and no error `Alert` is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `shows a pending saga step without a failure item or alert`, `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_PendingOrder`

#### Scenario: No tracking information shows Empty

- **WHEN** an order has neither shipment checkpoints nor saga steps
- **THEN** `timeline-empty` renders an `Empty` with the configured text
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderTimeline.test.tsx` › OrderTimeline › shows an empty state when there is neither shipment nor saga. Not verifiable end to end: every order created through the edge has saga steps, so an order with neither a shipment nor saga steps cannot be seeded.

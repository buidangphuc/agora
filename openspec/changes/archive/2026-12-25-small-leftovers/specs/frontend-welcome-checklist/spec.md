## MODIFIED Requirements

### Requirement: Three-step activation checklist

Within the same 14-day window the panel SHALL render a checklist with the steps "Theo dõi một shop" (done when
`ListFollowedSellers` returns at least one seller), "Thêm địa chỉ giao hàng" (done when `ListAddresses` returns at least
one address) and "Đặt đơn đầu tiên" (done when `ListBuyerOrders` returns at least one order whose status is not cancelled). Each undone step SHALL link
to `/account/following`, `/account/addresses` and `/` respectively. The checklist SHALL hide when all three steps are
done or when `agora_checklist_dismissed=1` is present. The panel SHALL read the account age first and SHALL make no other read when the
age is unknown or outside the window.

#### Scenario: W16 Steps ticked from the reads
- **WHEN** a buyer in the window follows one shop, has no address and no order
- **THEN** the system SHALL render the first step done and the second and third steps not done
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W16 renders welcome-checklist with one welcome-step per step carrying data-done`, `apps/buyer/src/lib/gateway/follow.test.ts` `listFollowedSellers resolves names with one batch call`, `apps/buyer/src/lib/gateway/addresses.test.ts` `listAddresses maps proto addresses to view models`, `apps/buyer/src/lib/gateway/orders.test.ts` `listBuyerOrders defaults the status filter and maps results`

#### Scenario: W17 All done hides the checklist
- **WHEN** all three reads return at least one item
- **THEN** the system SHALL render no checklist
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W17 all three done renders no checklist and no hide control`

#### Scenario: W18 One read fails
- **WHEN** `ListAddresses` fails with Unavailable and the other two reads succeed
- **THEN** the system SHALL render the address step as not done and the other two steps from their own results
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W18 One read fails`

#### Scenario: W19 Dismiss the checklist
- **WHEN** the buyer clicks "Ẩn danh sách" on the checklist
- **THEN** the system SHALL set `agora_checklist_dismissed=1` with the same attributes as W14
- **AND** the checklist SHALL be absent afterwards while the banner state is unchanged
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W19 the checklist cookie hides the checklist and keeps the banner`, `apps/buyer/src/features/welcome/actions.test.ts` `W19 checklist sets agora_checklist_dismissed=1`

#### Scenario: W20 Account older than 14 days
- **WHEN** a buyer whose account is 30 days old opens `/`
- **THEN** the system SHALL render neither banner nor checklist regardless of cookie state
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W20 renders neither banner nor checklist for a 30 day old account even with no cookies`

#### Scenario: W21 Slow read times out at 2 s
- **WHEN** `ListAddresses` does not answer within 2 s while the buyer opens `/`
- **THEN** the system SHALL render the address step as not done within 2.5 s of the request, with the other panel parts rendered from their own results
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W21 Slow read times out at 2 s`

#### Scenario: W24 Expired or used voucher
- **WHEN** `ListMyVouchers` returns a `NEW_USER` voucher whose `ends_at` is in the past or whose `used` equals its `quota` for a buyer in the 14-day window
- **THEN** the system SHALL render no voucher code and not render "Voucher đang được chuẩn bị"
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W24 Expired or used voucher`

#### Scenario: W25 Cancelled order does not tick the first-order step
- **WHEN** `ListBuyerOrders` returns only orders with status cancelled
- **THEN** the system SHALL render the "Đặt đơn đầu tiên" step as not done
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W25 only cancelled orders leave the first-order step not done`, `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W17 all three done renders no checklist and no hide control`

#### Scenario: W26 Pending text expires with the account age (boundary)
- **WHEN** a buyer whose account is 2 hours old has no `NEW_USER` voucher in a successful `ListMyVouchers`
- **THEN** the system SHALL render no voucher line and not render "Voucher đang được chuẩn bị"
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W26 Pending text expires with the account age (boundary)`

#### Scenario: W27 Picker read times out
- **WHEN** `ListMyVouchers` does not answer within 2 s while the payment step renders
- **THEN** the system SHALL render the picker with the platform vouchers only and no error banner within 2.5 s of the request
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/promotion.test.ts` `W27 Picker read times out`
#### Scenario: W23 Anonymous visitor on an account page (permission)
- **WHEN** an anonymous visitor opens `/account/following`
- **THEN** the system SHALL redirect to `/login` without rendering the checklist or issuing any of its reads
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `redirects an anonymous visitor to /login without reading the follow list`

#### Scenario: W27 An old account costs one read
- **WHEN** a buyer whose account is 30 days old, or whose age is unknown, opens `/`
- **THEN** the system SHALL call `GetMyAccount` once and SHALL NOT call `ListMyVouchers`, `ListFollowedSellers`, `ListAddresses` or `ListBuyerOrders`
- **VERIFIED BY**: `apps/buyer/src/features/welcome/WelcomePanel.test.tsx` `W27 an account outside the window costs one read`

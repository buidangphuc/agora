## ADDED Requirements

### Requirement: One code reads with the same words in every app

The state of a voucher SHALL be derived by one function of the shared contract package from `active`, `starts_at`, `ends_at`,
`used` and `quota`, in the order stopped, ended (from `ends_at` on), exhausted, upcoming and running, and SHALL read "Đã ngừng",
"Đã kết thúc", "Hết lượt", "Chưa bắt đầu" or "Đang chạy" in the admin and seller apps. An order status SHALL read "Chờ xử lý",
"Đã thanh toán", "Đang giao hàng", "Đã hoàn thành" or "Đã hủy" in badges, tabs, filters and steppers of all three apps, from one
table. A status that the table does not know SHALL NOT show its code and SHALL read "Không xác định".

#### Scenario: Words: A voucher with no use left
- **WHEN** a seller opens the vouchers of the shop and one voucher has `used` equal to `quota` inside its window
- **THEN** its row reads "Hết lượt", as in the admin app
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `a voucher with no use left reads as in admin`, `packages/web/contract/src/views/vouchers.test.ts` `reads a voucher %s`

#### Scenario: Words: An order status in the tabs and steps
- **WHEN** a buyer or a seller reads the order tabs or the seller reads the steps of an order
- **THEN** a completed order reads "Đã hoàn thành" and a shipped one "Đang giao hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/fulfilment.test.ts` `names each step with the order status words`, `apps/buyer/src/features/order/OrderStatusTabs.test.tsx` `links each tab to its status without a page and shows counts`

#### Scenario: Words: An order status that is not known
- **WHEN** the gateway maps an order whose status is unspecified or not in the table
- **THEN** its status reads "Không xác định" and not the code
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `names an order status it does not know`

### Requirement: Staff read words, not codes

The admin app SHALL show the reason of an account status, the health of a service and the status and reasons of tracking
quality with Vietnamese labels, and SHALL show "Không xác định" for a code it does not know. An empty status reason SHALL stay
empty.

#### Scenario: Words: The reason of a suspended account
- **WHEN** a member of staff reads the users list or the page of a customer whose status reason is `scam`
- **THEN** the reason reads "Lừa đảo" and the code is not shown
- **VERIFIED BY**: `apps/admin/src/app/admin/customers/[userId]/page.test.tsx` `names the reason of the account status`, `apps/admin/src/features/admin/domain/codeLabels.test.ts` `account status reason %j`

#### Scenario: Words: Service health and tracking quality on the cockpit
- **WHEN** the cockpit shows a degraded service and degraded tracking data
- **THEN** both read "Suy giảm" and each tracking reason has its own words
- **VERIFIED BY**: `apps/admin/src/lib/gateway/cockpit.contract.test.tsx` `shows every figure of a complete answer`, `apps/admin/src/features/admin/domain/codeLabels.test.ts` `tracking reason %j`

## MODIFIED Requirements

### Requirement: The Khiếu nại tab is admin-only

`/admin/disputes` SHALL redirect to `/login` (through `redirectGuestToLogin`) when there is no principal or token, SHALL render the 403 `Result` titled "Không có quyền" when the principal lacks `dispute.view`, and SHALL call neither `ListDisputes` nor `GetDispute` in either case. A gateway `PermissionDenied` SHALL render the same 403 and `Unauthenticated` SHALL redirect to `/login`.

#### Scenario: Anonymous visitor on the dispute tab is redirected to login
- **WHEN** a request with no session opens `/admin/disputes`
- **THEN** the page redirects to `/login` and `ListDisputes` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `redirects an anonymous visitor on the dispute page`

#### Scenario: Non-admin sees the 403 result on the dispute tab
- **WHEN** a signed-in buyer without `dispute.view` opens `/admin/disputes`
- **THEN** the page renders status 403 with "Không có quyền" and `ListDisputes` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `renders 403 without dispute.view`

#### Scenario: Gateway refusal and expired session
- **WHEN** the principal has `dispute.view` and `ListDisputes` answers `PermissionDenied`, then `Unauthenticated`
- **THEN** the first render shows the 403 result and no rows, the second redirects to `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `maps gateway PermissionDenied and Unauthenticated on the dispute page`

#### Scenario: A buyer opening the tab in the browser is refused
- **WHEN** a signed-in buyer opens `/admin/disputes` in the browser
- **THEN** the page shows "Không có quyền" and no dispute list
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `renders 403 without dispute.view`

### Requirement: Admins list disputes oldest first, filtered by status

For an admin the tab SHALL call `ListDisputes` once per render with the `status` from the URL (default OPEN) and `page.pageSize = 20`, SHALL render the rows in the returned order (oldest first), and SHALL render a "Trang sau" link only when `next_cursor` is non-empty; the link SHALL keep the status filter and set the cursor. An unknown `status` value SHALL fall back to OPEN. A failed call SHALL show "Không tải được danh sách khiếu nại. Vui lòng thử lại sau." and no rows.

#### Scenario: Default list is OPEN, 20 per page
- **WHEN** an admin opens `/admin/disputes` with no filter
- **THEN** `ListDisputes` is called once with `status = OPEN`, `pageSize = 20` and an empty cursor
- **VERIFIED BY**: `apps/admin/src/lib/gateway/disputes.test.ts` `listDisputes defaults to OPEN and page size 20`

#### Scenario: Status filter and server order
- **WHEN** an admin opens the tab with `status=investigating` and the server returns three disputes with ascending `created_at`
- **THEN** the call carries `status = INVESTIGATING` and the rows appear in the returned order
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `keeps the server order and applies the status filter`

#### Scenario: Non-admin token is denied the list
- **WHEN** `ListDisputes` answers `PermissionDenied` for a token the page believed to be admin
- **THEN** `listDisputes` returns the `forbidden` result with no rows and no server error text (the page renders it as 403, see "Gateway refusal and expired session")
- **VERIFIED BY**: `apps/admin/src/lib/gateway/disputes.test.ts` `listDisputes maps PermissionDenied to forbidden`

#### Scenario: Unknown status falls back to OPEN
- **WHEN** the URL has `status=bogus`
- **THEN** the call carries `status = OPEN`
- **VERIFIED BY**: `apps/admin/src/lib/gateway/disputes.test.ts` `ignores an unknown status`

#### Scenario: Next page link carries the cursor
- **WHEN** the response has `next_cursor` "c2" under filter `status=open`
- **THEN** the panel renders a "Trang sau" link to `/admin/disputes?status=open&cursor=c2`, and no link when `next_cursor` is empty
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `builds the next link from the filter and cursor`

#### Scenario: Admin tab has no disputes
- **WHEN** `ListDisputes` returns an empty list
- **THEN** the panel shows "Không có khiếu nại nào"
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows the empty state`

#### Scenario: Load failure
- **WHEN** `ListDisputes` fails with `UNAVAILABLE`
- **THEN** the panel shows "Không tải được danh sách khiếu nại. Vui lòng thử lại sau." with no rows and no server error text
- **VERIFIED BY**: `apps/admin/src/lib/gateway/disputes.test.ts` `listDisputes maps UNAVAILABLE to an error result`

#### Scenario: Deep link opens one dispute
- **WHEN** an admin opens `/admin/disputes?dispute=d-1`, then a dispute id the server answers `NOT_FOUND` for
- **THEN** `GetDispute` is called with the id; the first shows that dispute's detail (reason, status and its actions) and the second shows "Không tìm thấy khiếu nại này."
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `deep link renders the dispute detail`; `apps/admin/src/lib/gateway/disputes.test.ts` `getDispute maps NOT_FOUND to not_found`

#### Scenario: Row detail and unsafe evidence URL
- **WHEN** a dispute has evidence URLs "https://x.test/a.jpg" and "javascript:alert(1)"
- **THEN** the first is an anchor with `rel="noopener noreferrer"` and the second is plain text with no anchor
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `links only http and https evidence`

### Requirement: Admin actions follow the dispute state machine

The panel SHALL offer only the transitions the server allows: for OPEN "Bắt đầu điều tra" and "Từ chối"; for INVESTIGATING "Cập nhật ghi chú", "Giải quyết" and "Từ chối"; for RESOLVED and REJECTED no action. After a successful action the panel SHALL show that dispute's detail at `/admin/disputes?dispute=<id>` (loaded through `GetDispute`) with its new status and the actions of that status, whatever the list filter was. Each action SHALL call `ResolveDispute` once with the target status, the note as `resolution` and, for "Giải quyết" on a dispute with a `return_id`, the chosen ruling. "Giải quyết" on a return-linked dispute SHALL be refused locally until a ruling is chosen. Choosing "Người mua thắng" SHALL first show the confirmation "Xác nhận phán quyết người mua thắng? Yêu cầu trả hàng đang chờ hoặc bị từ chối sẽ được duyệt. Đơn đã thanh toán trực tuyến sẽ được hoàn tiền; với đơn COD, hệ thống không hoàn tiền.", and the call SHALL be sent only after "Xác nhận" (the text does not promise a refund, since a COD order stops at APPROVED). A dispute without `return_id` SHALL send no ruling.

#### Scenario: Actions offered per status
- **WHEN** the panel renders one dispute each in OPEN, INVESTIGATING, RESOLVED and REJECTED
- **THEN** OPEN shows "Bắt đầu điều tra" and "Từ chối" but no "Giải quyết"; INVESTIGATING shows "Cập nhật ghi chú", "Giải quyết" and "Từ chối"; RESOLVED and REJECTED show no action
- **VERIFIED BY**: `apps/admin/src/features/dispute/domain/allowedActions.test.ts` `offers the server state machine only`

#### Scenario: Start investigating
- **WHEN** an admin clicks "Bắt đầu điều tra" on an OPEN dispute
- **THEN** `ResolveDispute` is called once with `status = INVESTIGATING`, and the panel shows that dispute's detail at `?dispute=<id>` with "Đang điều tra" and the actions "Cập nhật ghi chú", "Giải quyết" and "Từ chối"
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `resolveDisputeAction moves OPEN to INVESTIGATING`; `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows the dispute detail with its new status after an action`

#### Scenario: Ruling is required for a return-linked dispute
- **WHEN** an admin clicks "Giải quyết" on an INVESTIGATING dispute that has a `return_id` without choosing a ruling
- **THEN** the panel shows "Vui lòng chọn phán quyết." and `ResolveDispute` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `requires a ruling for a return-linked dispute`

#### Scenario: Buyer-favour needs confirmation
- **WHEN** an admin picks "Người mua thắng" and clicks "Giải quyết"
- **THEN** the panel shows "Xác nhận phán quyết người mua thắng? Yêu cầu trả hàng đang chờ hoặc bị từ chối sẽ được duyệt. Đơn đã thanh toán trực tuyến sẽ được hoàn tiền; với đơn COD, hệ thống không hoàn tiền." and `ResolveDispute` is called only after "Xác nhận", with `status = RESOLVED` and `ruling = BUYER_FAVOUR`; "Hủy" sends nothing
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `confirms a buyer-favour ruling before sending`

#### Scenario: Seller-favour and reject send the right payload
- **WHEN** an admin resolves with "Người bán thắng", then rejects another dispute with a note
- **THEN** the first call has `status = RESOLVED`, `ruling = SELLER_FAVOUR`; the second has `status = REJECTED` and no ruling
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `sends seller-favour and reject payloads`

#### Scenario: Dispute without a return takes no ruling
- **WHEN** an admin resolves an INVESTIGATING dispute with no `return_id`
- **THEN** no ruling control is shown and `ResolveDispute` is called with `status = RESOLVED` and no ruling
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `omits the ruling for a dispute without a return`

#### Scenario: Server refuses the transition
- **WHEN** `ResolveDispute` answers `FAILED_PRECONDITION`, or `INVALID_ARGUMENT`
- **THEN** the action returns "Không thể chuyển khiếu nại sang trạng thái này." without the server error text, and the panel shows it while the dispute keeps its status and actions
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `maps a refused transition`; `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows an action error and keeps the status`

#### Scenario: Audit service is down
- **WHEN** `ResolveDispute` answers `UNAVAILABLE`
- **THEN** the action returns "Hệ thống kiểm toán tạm thời không khả dụng. Chưa có thay đổi nào được lưu.", and the panel shows it while the dispute keeps its status and actions
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `maps UNAVAILABLE to the audit-down message`; `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows an action error and keeps the status`

#### Scenario: Resolve times out
- **WHEN** `ResolveDispute` does not answer within 5 s
- **THEN** the action returns "Chưa rõ thao tác đã được lưu hay chưa. Vui lòng tải lại trang để xem trạng thái hiện tại." (not the audit-down text) and revalidates `/admin/disputes`
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `maps a resolve timeout to the unknown-state message`

#### Scenario: Non-admin cannot call the action
- **WHEN** the resolve server action runs for a principal without `dispute.decide`
- **THEN** it returns a refusal and `ResolveDispute` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `refuses a non-admin before calling the gateway`

#### Scenario: Double click on a resolve sends one request
- **WHEN** an admin clicks "Xác nhận" twice before the call returns
- **THEN** `ResolveDispute` is called exactly once
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `is single-flight`

#### Scenario: Admin investigates and rules for the buyer in the browser
- **WHEN** an admin opens the OPEN dispute created by the buyer at `/admin/disputes?dispute=<id>`, clicks "Bắt đầu điều tra", and on the same detail (now "Đang điều tra") picks "Người mua thắng", clicks "Giải quyết" and "Xác nhận"
- **THEN** the dispute detail shows "Đã giải quyết" and, after the buyer reloads the order, the return shows "Đã hoàn tiền" and the dispute shows "Người mua thắng"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/dispute_cases_ui.feature` `Admin investigates and rules for the buyer in the browser`

#### Scenario: Seller-favour ruling moves no return in the browser
- **WHEN** an admin opens an INVESTIGATING return-linked dispute at `/admin/disputes?dispute=<id>` and resolves it with "Người bán thắng"
- **THEN** the buyer's order shows the dispute "Đã giải quyết" with "Người bán thắng" and the return status text is unchanged ("Đã từ chối")
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeSellerFavourNoop`; `apps/buyer/src/lib/gateway/disputes.test.ts` `maps SELLER_FAVOUR ruling text`; `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `lists disputes with status and ruling in server order`

#### Scenario: Admin cannot skip investigation in the browser
- **WHEN** an admin opens an OPEN dispute in the browser
- **THEN** the row shows "Bắt đầu điều tra" and "Từ chối" and no "Giải quyết" button
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `offers only OPEN transitions on an open dispute`

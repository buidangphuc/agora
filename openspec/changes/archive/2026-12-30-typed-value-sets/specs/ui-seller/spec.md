## MODIFIED Requirements

### Requirement: The wallet ledger shows Vietnamese type labels

The `/seller/wallet` ledger Table SHALL show a Vietnamese label for each wallet transaction type: ORDER_SETTLEMENT
"Thanh toán đơn hàng", PAYOUT "Rút tiền", REFUND_DEDUCTION "Hoàn tiền cho người mua", COMMISSION "Phí hoa hồng",
COMMISSION_REVERSAL "Hoàn phí hoa hồng", SUBSCRIPTION_FEE "Phí gói người bán", AD_SPEND "Chi phí quảng cáo",
PLATFORM_VOUCHER_CLAWBACK "Thu hồi hỗ trợ mã giảm giá sàn". The status SHALL read "Đang xử lý", "Hoàn tất" or "Bị từ chối". A type or
status that this build does not know SHALL be shown as "Không xác định".

#### Scenario: Commission rows are labelled

- **WHEN** the seller opens `/seller/wallet` after an order settled with commission 14 000
- **THEN** the ledger shows a row "Thanh toán đơn hàng" and a row "Phí hoa hồng" with amount "-₫14.000", and the text
  "COMMISSION" appears in no cell
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger rows show Vietnamese types and statuses`

#### Scenario: Every known type has a label

- **WHEN** the label function receives each named value of `WalletTransactionType` and of `WalletEntryStatus`
- **THEN** it returns a Vietnamese label of its own for each
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `has its own Vietnamese label for every value of the contract`

#### Scenario: Unknown or empty type falls back

- **WHEN** a ledger entry has a type or status that this build does not know, or none
- **THEN** the cell shows "Không xác định" and the page does not error
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Ledger load failure keeps the existing error state

- **WHEN** `ListLedgerEntries` fails while the wallet page loads
- **THEN** the page shows "Không tải được lịch sử giao dịch" with "Thử lại" and no label is rendered from stale data
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger error keeps the retry state`

#### Scenario: Guest cannot see the ledger

- **WHEN** a visitor without a session requests `/seller/wallet`
- **THEN** the visitor is redirected to login and the response contains no ledger rows
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `guest is redirected to login`

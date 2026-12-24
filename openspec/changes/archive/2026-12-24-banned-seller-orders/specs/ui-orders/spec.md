## ADDED Requirements

### Requirement: The order detail explains the cancel of an unavailable seller's order

The buyer order detail SHALL say in the "Đơn hàng đã hủy" alert that the seller cannot deliver when `cancel_reason` is
`CANCEL_REASON_SELLER_UNAVAILABLE`. It SHALL mention the refund only when the order was paid, and SHALL NOT say that the
seller is banned.

#### Scenario: Seller ban: The order detail names a neutral reason
- **WHEN** the buyer opens an order `CANCELLED` with `CANCEL_REASON_SELLER_UNAVAILABLE`, one that was paid and one that was not
- **THEN** both show "Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn."
- **AND** only the paid order adds "Số tiền đã thanh toán sẽ được hoàn lại."
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `Seller ban: the order detail names a neutral reason - seller unavailable cancel`

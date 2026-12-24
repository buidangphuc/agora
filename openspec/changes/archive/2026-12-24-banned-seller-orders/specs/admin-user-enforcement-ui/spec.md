## ADDED Requirements

### Requirement: The status form warns what a ban does to orders

While "Cấm" is chosen in the row action form, the form SHALL warn that every unshipped order of the seller will be cancelled,
that paid orders will be refunded, and that lifting the ban does not restore them. It SHALL show no warning for another status.

#### Scenario: Seller ban: The ban form warns about unshipped orders
- **WHEN** an admin chooses "Cấm" in the status form of a user, then "Tạm khóa", and later submits a ban
- **THEN** the form shows "Cấm sẽ hủy mọi đơn chưa giao của người bán này và hoàn tiền các đơn đã thanh toán. Bỏ cấm không khôi phục đơn đã hủy." as the description of the status field only while "Cấm" is chosen
- **AND** the warning does not stay after the form is submitted
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `warns that a ban cancels orders (Seller ban: The ban form warns about unshipped orders)`

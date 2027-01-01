# seller-inbox Specification

## Purpose
Says how a seller reads notices in the seller app.

## Requirements

### Requirement: The seller app has an inbox

The seller app SHALL offer `/seller/notifications` "Thông báo" in its menu, on the sidebar and in the drawer, with the number of unread notices of the audience SELLER. The page SHALL list only notices of this audience, newest first, 20 to a page, in the words of `packages/web/contract`, SHALL open the link of a notice and mark it as read, and SHALL mark all notices of this audience as read. A link to a conversation SHALL open on the buyer app. A failed read SHALL say so and SHALL NOT say that there are no notices.

#### Scenario: Seller inbox: The notices of the shop

- **WHEN** a seller with 25 notices as a seller, 2 of them unread, and 3 as a buyer opens the page and goes to its second page
- **THEN** 20 and 5 notices are listed, none of the buyer, the unread ones are marked with a text for screen readers, and the menu reads 2
- **VERIFIED BY**: `apps/seller/src/app/seller/notifications/page.test.tsx` `lists the notices of the shop`

#### Scenario: Seller inbox: Reading leaves the other inbox alone

- **WHEN** the seller opens an unread notice, and then presses "Đánh dấu tất cả đã đọc" twice
- **THEN** the notice is marked once and its page opens, and one call marks the audience SELLER only
- **VERIFIED BY**: `apps/seller/src/features/seller/NotificationList.test.tsx` `marks only the notices of the shop`

#### Scenario: Seller inbox: Each link opens a page that exists

- **WHEN** the test walks the links of every code for a seller and of a chat notice
- **THEN** each path is a page of the seller app, and `/chat/<thread>` leads to the buyer app
- **VERIFIED BY**: `apps/seller/src/app/notificationLinks.contract.test.ts` `the notification link %s opens the page %s`

#### Scenario: Seller inbox: Not loaded is not empty

- **WHEN** the list fails, the count fails, and a person without a shop opens the page
- **THEN** the page says "Chưa tải được thông báo." with a way to try again, the menu shows no number, and the person gets the page to open a shop
- **VERIFIED BY**: `apps/seller/src/app/seller/notifications/page.test.tsx` `a failed read is not an empty inbox`

#### Scenario: Seller inbox: A seller hears of a cancel in the seller app

- **WHEN** a buyer pays an order, cancels it, and its seller opens "Thông báo" in the seller app
- **THEN** the seller finds one new order and one cancel that names the order, and the buyer's own inbox has no notice about the own cancel
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/seller_inbox.feature` `Seller inbox: A seller hears of a cancel in the seller app`

#### Scenario: Undo feedback: A rejected return is told with its reason and its deadline

- **WHEN** a seller rejects a return with "hàng đã qua sử dụng" and the buyer opens the inbox and follows the notice
- **THEN** the notice names the reason and the last day to complain, and the page it opens shows the same two and offers "Khiếu nại lên Agora"
- **VERIFIED BY**: `e2e/tests/e2e/features/order/undo_feedback.feature` `Undo feedback: A rejected return is told with its reason and its deadline`

## ADDED Requirements

### Requirement: The header of a phone is one row

Below `md` the header of the buyer app SHALL be one row of menu, search and cart. Every other header link, the account
links and sign-out SHALL be in the menu, which closes when a link is chosen.

#### Scenario: A phone shows menu, search and cart

- **WHEN** a page of the shop is drawn below `md`
- **THEN** the utility row and the logo are not shown and the menu button, the search and the cart share one row, without the utility row or the logo
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `is one row below md: menu, search and cart, with the utility row and the logo hidden`

#### Scenario: The menu holds the rest

- **WHEN** a signed-in buyer or a visitor opens the menu
- **THEN** the buyer finds the account links and "Đăng xuất", and the visitor finds "Đăng Ký" and "Đăng Nhập"
- **VERIFIED BY**: `apps/buyer/src/components/shell/MobileMenu.test.tsx` `holds the rest of the header for a signed-in buyer`, `offers a guest sign-up and sign-in, and no account links`, `closes when a link is chosen`

### Requirement: The shell has no dead control and is easy to touch

The header and footer SHALL hold no control that does nothing and no link that leads elsewhere than its label says, and
their controls SHALL be at least 44 px high.

#### Scenario: No dead or misleading entry is left

- **WHEN** the shell is drawn
- **THEN** it does not show a help, language or social placeholder, and not a help entry that leads to the search or the chat
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `has no control that does nothing and no link that leads elsewhere than its label`

#### Scenario: Controls of the shell are 44 px

- **WHEN** the shell is drawn
- **THEN** header and footer controls and the search input are at least 44 px high
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `gives every header and footer control 44 px`; `apps/buyer/src/features/search/SearchBar.test.tsx` `has a 44 px input`

### Requirement: A phone shows one main action per checkout step

Below `lg` the continue and place-order actions SHALL be in the bottom bar only.

#### Scenario: The page holds no second button

- **WHEN** a buyer is on a checkout step below `lg`
- **THEN** the in-page "Tiếp tục" and "Đặt hàng" are not shown and the bar holds the action
- **VERIFIED BY**: `apps/buyer/src/features/order/CheckoutSteps.test.tsx` `hides the in-page continue below lg, where the bottom bar holds it`; `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `hides the in-page button below lg, where the bottom bar holds it`

## MODIFIED Requirements

### Requirement: Staff search and suspend shops

`/admin/shops` SHALL list shops with name, slug, owner, province, status and the reason of a suspension, newest first and paged, with a search by the start of the name or the slug and filters by owner id and status, kept in the address. A holder of `shop.suspend` SHALL see "Tạm dừng", which needs a reason code of the suspension list and, for "Khác", a note of at most 500 characters, and "Bỏ tạm dừng", both confirmed in a dialog; a holder of `shop.view` only SHALL see neither. The server action SHALL ask for `shop.suspend` again. A failed audit SHALL show that nothing was changed.

#### Scenario: Shop list: Search and pages
- **WHEN** staff search by name, filter by "Tạm dừng" and go to the next page
- **THEN** the call holds all three, and the address can be reloaded
- **VERIFIED BY**: `apps/admin/src/app/admin/shops/page.test.tsx` `keeps search, status and cursor in the address`

#### Scenario: Shop list: Suspend
- **WHEN** a member with both permissions suspends without a reason and then with one, and lifts it again
- **THEN** the confirmation is disabled without one and nothing is sent, the others send one call each
- **VERIFIED BY**: `apps/admin/src/features/shops/ShopsView.test.tsx` `asks for a reason before it suspends`

#### Scenario: Shop list: View only
- **WHEN** a member with `shop.view` only opens the page and calls the action
- **THEN** no button is drawn and the action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/shops/actions.test.ts` `refuses a suspension without shop.suspend`

#### Scenario: Shop list: The team suspends, another team cannot
- **WHEN** a member of a group with `shop.view` and `shop.suspend` suspends a shop on the screen, and a member of a voucher group opens the page and calls the RPC
- **THEN** the product of the shop leaves the search and returns after the suspension is lifted, and the second member sees "Không có quyền" and gets HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_rules.feature` `Shop rules: The shop team suspends a shop`

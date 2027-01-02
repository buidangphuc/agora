## MODIFIED Requirements

### Requirement: A return is offered when the server allows it

The buyer app SHALL offer "Yêu cầu trả hàng" exactly when `ListOrderUndos` answers REQUEST_RETURN, once, in the header of the order page, also after a rejected return and after a refund of a part, with the limit of the quote. While a claim without goods stands, which is one that is neither rejected nor closed, the same button SHALL read "Yêu cầu hoàn thêm tiền". For a COMPLETED order with a window it SHALL show "Có thể gửi yêu cầu trả hàng / hoàn tiền đến <date>" while REQUEST_RETURN is offered, which is true for a claim of either kind, and "Đã hết thời hạn trả hàng" only once the window has ended. The refusals RETURN_WINDOW_CLOSED, ORDER_NOT_DELIVERED, ORDER_NOT_RETURNABLE, NOTHING_TO_RETURN, REFUND_AMOUNT_INVALID, CLAIMED_WITHOUT_GOODS, RETURN_UNITS_TAKEN and REQUEST_KEY_TAKEN SHALL each have a fixed Vietnamese text.

#### Scenario: Undo screens: The offer follows the answer

- **WHEN** the detail of an order on the road, a delivered, a completed and a cancelled one is rendered with and without REQUEST_RETURN in the answer, and with a rejected return in the list
- **THEN** the button is shown once, in the header, exactly with the action, also beside the rejected return, and never without it
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers a return as the answer says`, `apps/buyer/src/features/order/UndoSection.test.tsx` `leaves the offer of a return to the header of the page`

#### Scenario: Undo screens: A claim without goods leaves only money to ask for

- **WHEN** a completed order with REQUEST_RETURN has a claim without goods that waits, is refunded, is in dispute or is rejected, or a refunded claim with goods
- **THEN** the button reads "Yêu cầu hoàn thêm tiền" for the first three and "Yêu cầu trả hàng" for the others
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `asks only for more money while a claim without goods stands (%s)`, `apps/buyer/src/lib/gateway/undos.contract.test.ts` `reads whether a claim without goods stands (kind %i, stage %i)`

#### Scenario: Undo screens: The window stays readable

- **WHEN** a completed order is shown with REQUEST_RETURN one day before and without it at the end of its return window, one without a window, and one that has no time of delivery while its window is open
- **THEN** the first shows "Có thể gửi yêu cầu trả hàng / hoàn tiền đến" with the date, the second "Đã hết thời hạn trả hàng", and the last two neither
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `return action and window text inside the window`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `window closed text replaces the return action`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `completed order without window shows no return deadline`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `no closed text while the window is open`

#### Scenario: Undo screens: A refused request is explained

- **WHEN** `CreateReturnRequest` is refused with each of the eight reasons, and for an order of another buyer
- **THEN** the action answers the fixed text of the reason, and the generic text for the last
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `window closed refusal is explained`, `apps/buyer/src/features/order/returns.actions.test.ts` `foreign order return is refused`

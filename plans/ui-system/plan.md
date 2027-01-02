# UI system: one behaviour for one task in the four apps

Status: approved by the owner on 2027-01-02 ("Theo hết đề xuất"), all 17 decisions of section 2 as recommended. Two of them wait for a third party, see there.
Proposal with drawings and samples: https://claude.ai/artifact/7GnQdGd3cptwYvyPENbPhA (private to the owner). Findings were read at `e75962276`; recheck each package against the current `main`.

## 1. Goal

The shared controls are good. What is missing is the layer above them: confirming, filtering, paging, showing an error and laying out a page are built again on each screen. This plan adds that layer, moves the screens to it and deletes the copies. The best UX counts, not a new look: colours, font and radii stay.

Rules for every wave:
- A component is shared only with three real uses that should change together. It is done when the copies it replaces are deleted.
- An error stays where the user decided, until it is solved. A toast only confirms success.
- A message shows a cause and numbers that the backend sent. The words live once in `packages/web/contract`. No business number is typed into a sentence.
- A reason is a code with an optional note. Free text stays for the words of a user, with a length limit and the content check.
- Every control is at least 44 px high.

## 2. Decisions of the owner

| # | Question | Decision |
|---|---|---|
| 1 | Start with what | the harmful faults, then the components |
| 2 | Money format | `100.000đ` everywhere |
| 3 | What asks for confirmation | every action that moves money or goods, blocks a person, closes a dispute or cannot be undone; bulk ship asks once |
| 4 | Buyer header on a phone | one row: menu, search, cart; the rest in the menu |
| 5 | Project notice and cookie box | one line with a link, and a compact box with refuse and accept of equal weight. **Waits for whoever answers for the legal text** |
| 6 | Lists on a phone | rows as blocks for the seller; admin keeps tables |
| 7 | Admin menu | side menu with named groups, can be folded |
| 8 | Controls below 44 px for staff | no |
| 9 | Icons | one open-source icon package (a new dependency, approved); name and licence are shown to the owner in the PR of wave 6 |
| 10 | Page title | work apps 24 px; buyer 24 px, 30 px on desktop |
| 11 | What a seller sees of a dispute | state, ruling and the reason of the buyer; no pictures, no staff note |
| 12 | Seller reports cash as paid after a ruling | yes, as before a ruling |
| 13 | Messages from the backend | codes and numbers from the backend, words in the contract package |
| 14 | Hand-written reasons | a code in all seven places, the note required only for "Khác". **The list of reasons of each place goes to the owner before B3** |
| 15 | Product attributes | brand, origin and weight first, not required in every category |
| 16 | Delivery phone | Vietnamese mobile numbers only, the rule of the login, stored as +84 |
| 17 | Staff notes after an account is erased | keep the code, delete the note, in the audit log too. **Waits for the DPO** |

## 3. Waves

| Wave | Content | Done when |
|---|---|---|
| 0 (built, `run/wave-0.md`) | nine harmful faults, section 4 | each has a test that was red first |
| 1 | disabled `Button`, invalid `Input` and `Select`, label size of `FormItem`, one money format | the winning style is checked on compiled CSS; one money formatter is left |
| 2 | buyer on a phone: header, `BottomBar`, order of floating layers, notice and cookie box | at 375x812 on a first visit at least 487 px are content; nothing covers the buy button |
| 3 | `ConfirmDialog`, `RefundQuote`, `Toast`, `UndoCard` | no action of decision 3 runs without a confirmation; a failed one keeps the dialog |
| 4 | `WorkNav`, `StatusTag`, `ErrorState`, `Pagination`, `Table` | a seller ships at 375 px without sideways scroll; each page is marked in its menu |
| 5 | `Textarea`, `MoneyField`, `FileUpload`, focus on the first wrong field, warning for unsaved work, one listing picker in seller | no raw select or textarea is left |
| 6 | `PageHeader`, `FilterBar`, `Icon`, checks against new copies, catalogue lists the adapters | a wrong sample turns the check red |
| B1 | a reason for the 56 refusals without one, numbers in limits and dates, words moved to the contract package | the contract test refuses a refusal without a reason |
| B2 | one form for phone, voucher code, SKU, bank account and bank reference; length limits in form, service and table; CHECK for code columns | three spellings of a phone give one value |
| B3 | `ReasonField` and the codes of seven places, with wave 5 | reports count by reason |
| B4 | brand, origin, weight, missing size lists; needs its own design | buyers filter by brand |

Waves 0 to 6 go in this order. B1 and B2 can run beside them. Decisions 11 and 12 are packages of the backend and go with B1.

## 4. Wave 0

Only the faults, with the components that exist. `ConfirmDialog` comes in wave 3. No contract change. Each package writes its own OpenSpec change.

### W0-A: buyer, assistant, cart and chat
Change `buyer-stop-harm`. Touches `apps/buyer/src/features/{assistant,cart,order,chat}`, `components/ui/FloatingChatBubble.tsx`, the cart page.

1. "Mua Ngay" on a card of the assistant goes to plain `/checkout`, so it buys what was in the cart. It SHALL put one unit of that listing into the cart with `addToCartAction` and open `/checkout?items=<item id of the answer>`, as `PurchaseContext.add(true)` does. A guest goes to the login and comes back to the listing. When the listing needs a variant or the service refuses, nothing is bought: find out what the service answers for a listing with variants, open `/listing/<id>` in that case, and show the refusal text otherwise. A second click while it runs does nothing. One `select_item` and one `ai_interaction` per click stay; a successful add also sends `add_to_cart` as the product page does. The test that fixes `href="/checkout"` changes. Modified requirement: `buyer-ai-surfaces-ui` "A click on an assistant card is reported with its answer", plus an added one for the purchase.
2. Below `lg` the cart never shows its notices. The bar SHALL show the reason above the disabled button: checkout is off, nothing is chosen ("Hãy chọn sản phẩm để mua"), and the note that the discount is worked out at checkout. The card on desktop shows the same. `MobileSummaryBar` takes the notice from `OrderSummary`; the end of the page stays clear of the taller bar. Check what checkout passes as `notice`, so that nothing appears twice there.
3. The chat bubble SHALL never lie over `mobile-summary-bar`, with and without a notice, as it already avoids `buy-bar`. Hide it on the cart below `lg` if a fixed offset cannot hold for both heights.
4. The chat SHALL show no "Trực tuyến" and no green dot, and the bubble no pulse: no data stands behind them.

### W0-B: buyer, hearts
Change `buyer-favourite-state`. Touches `apps/buyer/src/features/engagement`, `features/listing/ListingCard.tsx`, `lib/gateway/engagement.ts`, the shop layout, the favourites page.

Every heart on a card starts empty, success is told before the server answers, and a guest gets a success and then an error.
- One client provider in the shop layout knows the saved ids of a signed-in buyer. It reads them once after the page is shown, through a server action that walks `ListFavorites`; look up the largest page size that the service allows, stop at 500 ids and do not hide that limit in the code of the README. No call per card. A guest causes no call.
- Until the ids are known a heart is neutral and its click still works. A failed read leaves hearts empty and shows no error.
- All hearts of one listing on a page change together, also the one of the product page, which keeps its server value as the start.
- The heart changes at once, and goes back when the call fails. The success toast appears only after the answer. A guest who clicks goes to the login and comes back; no toast.
- On `/favorites` every heart starts full.
- The button is at least 44 px to touch; the drawn circle may stay small. `aria-pressed` carries the state and the name stays "Yêu thích" or "Bỏ thích", because e2e finds it.
Modified requirement: `ui-discovery` "Shared listing grid and card are the single product tile", plus an added one.

### W0-C: seller
Change `seller-stop-harm`. Touches `apps/seller/src/features/seller/{ShipOrderButton,SellerOrdersTable,SellerReturns,RejectReturnDialog,RefundConfirmDialog,PrintStyles}`, `domain/orderStatus.ts`, `app/seller/orders/[id]/page.tsx`, `app/seller/layout.tsx`.

1. Printing an order from its page prints the settlement card too, with commission and net amount. Everything outside the packing slip SHALL be hidden in print, and the slip SHALL hold no commission, net amount or wallet entry. Prefer one rule that shows only the slip over a list of things to hide, and check the bulk print page, which shares the stylesheet.
2. The list ships with one tap. "Giao cho Chuồn Chuồn" SHALL ask first in the list as on the order page; `withConfirm` goes, because every use confirms. The dialog names the order. The button SHALL appear only for an order that is paid or cash on delivery (`isToShip`), in the list and on the page; `isShippable` goes when nothing else uses it. Compare with the refusal in `contexts/ordering/order/internal/order/handover.go`.
3. In a return, refusing, refunding and reporting cash close their dialog before the answer is read, and the error is a toast of 3.5 seconds. On a failure the dialog SHALL stay open with its input and show the error inside, as `GoodsBackDialog` does; on success it closes. "Duyệt" has no dialog yet: its error SHALL stand in the card of that return until the next action. No error toast beside an inline error. A call that throws is a failure with "Chưa nhận được kết quả. Vui lòng thử lại.".
Modified requirements: `ui-seller` (order page and list), `seller-return-refund-ui` "The seller handles an order's returns from the order page".

### W0-D: admin, disputes
Change `dispute-decisions-ask-first`. Touches `apps/admin/src/features/admin/DisputeCasesPanel.tsx` and its tests, e2e steps of disputes.

Refusing a dispute and ruling for the seller are sent with one click, also from the list. Both SHALL first show a confirmation in the same inline `alertdialog` that a ruling for the buyer has, with "Xác nhận" and "Hủy", because e2e finds it by role and name:
- refuse: "Từ chối khiếu nại này? Khiếu nại sẽ đóng và người mua đọc được ghi chú xử lý."
- for the seller: "Xác nhận người bán thắng? Khiếu nại sẽ đóng và người mua không được nhận thêm tiền."
Check both sentences against what `order` and `payment` do after the ruling, also for a cash order, and report a difference. The dialog takes the focus, and "Hủy" gives it back. A changed ruling, note or amount closes an open confirmation. "Bắt đầu điều tra" and "Cập nhật ghi chú" stay without one. The end of a settled case ("Từ chối") asks too. Change every e2e step that refuses or rules for the seller.
Modified requirement: `dispute-cases-ui` "Staff rule on a dispute with an amount".

### Not in wave 0
The disabled button and the invalid field that look normal (wave 1). Confirmation for user bans, KYC and return approval (wave 3). The "15 ngày" in the texts of returns (B1).

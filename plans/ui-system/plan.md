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

## 5. One pull request for the rest

On 2027-01-02 the owner asked for all remaining findings in one pull request, released once ("làm hết các finding của bạn trong 1 PR rồi sẽ lên 1 lần"). So waves 1 to 6 and B1 to B4 are built on `feat/ui-system-wave-0` (PR 251) in three rounds. `findings.json` holds every finding with its evidence, its correction and the packages that solve it. A package reads its own entries: `jq '.[]|select(.packages|index("UI-A"))' plans/ui-system/findings.json`. A correction wins over the claim. An entry with several packages is solved by each in its own files. `none` means refuted or fine as it is.

What the order of section 3 wanted to protect stays true in the PR:
- Decision 5 (legal text) and decision 17 (erasing notes) are each one branch and one merge commit, merged last, so that each can be taken out with one revert. The description of the PR names both as waiting for a third party.
- The reason lists of decision 14 stand in 5.2. The owner reads them in the PR.

### 5.1 Rounds

| Round | Packages | Starts from |
|---|---|---|
| R1 | UI-A, UI-B, BE-ORDER, BE-PAYMENT, BE-CATALOG, BE-COMMUNITY, BE-GROWTH, BE-IDENTITY, BE-COMMS | this commit |
| R2 | WORDS, BUYER-SHELL, LEGAL, SELLER-SHELL, ADMIN-SHELL, SHIPPING | R1 merged |
| R3 | BUYER-SCREENS, BUYER-FORMS, SELLER-FORMS, SELLER-MONEY, ADMIN-DECISIONS, ADMIN-LISTS, ERASE, CHECKS | R2 merged |

Backend packages of R1 change no file of `apps/` or `packages/web/` except generated code. They keep the apps compiling: a field or a method that an app uses is added or extended in R1 and removed by nobody here. Each package owns one OpenSpec change named in its entry and writes its own migration with the next number of its context.

### 5.2 Reason lists

Each is an enum of its context with `_UNSPECIFIED` refused on write, a CHECK on the column and words in the contract package. The note is optional, and required for `OTHER`. Length limits stay or become 500 characters. The Vietnamese words are the labels.

| Place | Codes |
|---|---|
| Hide a review | SPAM "Spam hoặc quảng cáo", OFFENSIVE "Lời lẽ xúc phạm", PERSONAL_DATA "Lộ thông tin cá nhân", OFF_TOPIC "Không liên quan đến sản phẩm", FAKE "Đánh giá không có thật", OTHER "Khác" |
| Show it again | HIDDEN_BY_MISTAKE "Ẩn nhầm", APPEAL_ACCEPTED "Chấp nhận khiếu nại của người viết", OTHER "Khác" |
| Suspend a shop | PROHIBITED_GOODS "Bán hàng cấm", COUNTERFEIT "Bán hàng giả", FRAUD "Có dấu hiệu gian lận", UNDELIVERED_ORDERS "Nhiều đơn không giao", COMPLAINTS "Nhiều khiếu nại", IDENTITY_UNVERIFIED "Chưa xác minh được danh tính", OTHER "Khác" |
| Goodwill refund | LATE_DELIVERY "Giao trễ", MINOR_DAMAGE "Hư hỏng nhẹ, không trả hàng", SERVICE_FAILURE "Dịch vụ chưa tốt", PRICE_ERROR "Sai giá", PLATFORM_FAULT "Lỗi của sàn", OTHER "Khác" |
| Reject an AI answer | WRONG_FACT "Sai thông tin", UNGROUNDED "Không có căn cứ", UNSAFE "Không an toàn", OFF_TOPIC "Lạc đề", TONE "Giọng điệu không phù hợp", OTHER "Khác" |
| Open a dispute | NOT_RECEIVED "Chưa nhận được hàng", NOT_AS_DESCRIBED "Không đúng mô tả", DAMAGED "Hàng hư hỏng", WRONG_ITEM "Giao sai hàng", MISSING_ITEMS "Thiếu hàng", COUNTERFEIT "Nghi là hàng giả", REFUND_REFUSED "Người bán từ chối hoặc chưa hoàn tiền", OTHER "Khác" |
| Refund paid by hand | PROVIDER_REJECTED "Cổng thanh toán từ chối", PROVIDER_EXPIRED "Quá hạn hoàn qua cổng", ACCOUNT_CLOSED "Thẻ hoặc tài khoản đã đóng", PROVIDER_OUTAGE "Cổng thanh toán gặp sự cố", OTHER "Khác" |
| Staff close a cash claim or a dispute hold | PROOF_ACCEPTED "Đã xem bằng chứng", AGREED "Hai bên đã thỏa thuận", UNREACHABLE "Không liên lạc được", OPENED_BY_MISTAKE "Mở nhầm", OTHER "Khác" |

A code that the service can prove wrong for its case is refused with a reason. Drop a code that can never happen in the code and report it.

### 5.3 Packages of R1

**UI-A, controls and decisions** (`ui-controls`). Owns `packages/web/tokens`, `packages/web/ui/src/{Button,Input,NativeSelect,Toast,Dialog,format}*`, the adapters of these, new files for the components below, and every use of a money formatter in the apps.
1. A disabled `Button` is faded and loses its hover in each variant; an invalid `Input` and `Select` have a red border. A test compiles the real Tailwind CSS and checks the winning declaration. Give the class maps one state at a time, and not two classes that compete.
2. `FormItem`, `Radio` legend and `Input` have one label style (`text-sm font-semibold`). Information is never in the disabled text colour (library-07).
3. One money formatter, `formatMoney` of the contract package, `100.000đ`. `format.ts` of `ui`, the hand-made ones and their tests go. Change the e2e literals that read the old form.
4. New, all in `ui/src/adapters` with tests, an accessibility test and a state page entry:
   - `ConfirmDialog`: on `Modal`. Props: title, consequence, facts (label and value), confirm text (a verb, never "OK"), tone `normal` or `danger`, children for fields, `onConfirm` that returns `{ok}` or `{ok:false,error}`. It is locked while it runs, stays open with the error and the input after a failure or a throw (the text for a throw is "Chưa nhận được kết quả. Vui lòng thử lại."), closes after a success, runs once for two clicks, and gives the focus back. Cancel reads "Hủy".
   - `RefundQuote`: the lines of a refund (goods, shipping part, voucher taken back, total, who pays) from the quote view model, the same for seller and staff.
   - `Textarea` with label, help, error, counter and limit; `MoneyField`, a text input with thousands separators while typing, a caret that does not jump, a read-back and a whole number in the hidden field; `FileUpload` for one or more files with limit, progress, preview, retry and the one text for a failed upload; `ReasonField`, a select of codes plus a note that becomes required for `OTHER`.
   - `focusFirstError(form)` and `useLeaveGuard`, moved from seller into `ui`.
   - `Toast` only for success; the time is at least 5 s and stops on hover and focus.

**UI-B, frames and lists** (`ui-frames`). Owns the other files of `packages/web/ui` and `packages/web/scripts/catalog.mjs`. Both packages add lines to `index.ts` and `tokens.mjs`; keep them apart by adding next to related entries.
- `BottomBar`: fixed below `lg`, safe area, slots for a summary, a reason and one main action; it publishes its height as a CSS variable on the root, and content and other floating parts read it. One scale of layers in the tokens: content, sticky, bar, floating, notice, overlay, toast.
- `WorkNav`: groups with names, `aria-current="page"` for the longest matching path, a folded state kept in a cookie so the server draws it right, and a drawer on a phone. It takes the link list as data.
- `StatusTag`: tone and words from the contract view models; one tone per meaning (waiting, running, done, refused, stopped).
- `ErrorState`: words, retry, request id. `DataState` and the hand-made ones end in it.
- `Pagination` with a cursor mode: "Trang đầu", "Trang trước" and "Trang sau", page number. The way back is kept in the URL as a stack of cursors with a limit, so that the browser's back button works; write a pure helper for it.
- `Table`: `stack` shows a row as a block below `md` with header names as labels and the action at the end, full width; the scroll wrapper stays for the others.
- `PageHeader` (title size by app of decision 10, description, actions, back link), `FilterBar` (the chosen filter is visible and has `aria-current` or `aria-pressed`, "Xóa lọc"), `Icon` on `lucide-react` with a fixed list of names, size and `aria-hidden` unless it has a label.
- `UndoCard`: badge and tone by reader (buyer, seller, staff), and the time since when the state holds.
- The catalogue lists the adapters, because the apps use those.

**All backend packages.** Every refusal for a state or a limit has an ErrorInfo reason (`grpcx.Rule`) with the limit, the remaining amount or the date as metadata where the rule has one, and stands in `contracts/testdata/refusal-reasons.json`. Two causes never share a reason. Codes that only Go checks get a CHECK, in a migration that also works on the dev data: first map or clean the rows, then add the CHECK. The CHECK lists are tested against the Go list. Text from a user or staff has one limit in the service and the table, counted in characters. Publish the limits that a form needs in the contract as a constant that the web can read, when a pattern for it exists; else report it. Numbers that the apps type today are sent by the service.

**BE-ORDER** (`order-causes-and-codes`): `RETURN_WINDOW_CLOSED` and the order carry the window; the fee range and the free-shipping threshold are readable for the product page (public call, no login); the fee answer and the saga view send codes and numbers in place of sentences; voucher codes are stored upper-case and trimmed; an erased order holds empty values and its flag, not "Đã xóa"; `REPORT_CASH_PAID` is also allowed from `SELLER_OWES_RULED` (decision 12), the money effects compared with the path before a ruling; goodwill reason and close reason of 5.2; N-54: `AddToCart` of a listing with variants without a variant is refused with a reason.

**BE-PAYMENT** (`payment-causes-and-codes`): account number `^\d{6,19}$` and holder name upper-case without accents and without doubled spaces, in the service and the table; the last used account can be read so that the form can offer it, masked; the bank reference is normalised and unique; the reason of a refund by hand; the CHECKs; the refund quote tells staff the shipping part and the voucher part. PR 252 of another session changes `payment.proto`, `FEATURES.yaml`, `settlement.go` and `payout_queue.go`: touch these as little as possible and do not use `GetOrderSettlement`.

**BE-CATALOG** (`listing-attributes-and-causes`): three reasons for the one refusal of msgback-02. Attributes: a table `brands` (code, name, seeded with about 60 brands that fit the categories, plus `NO_BRAND`), `listings.brand_code` null or a known code, `brand_other` up to 50 characters that is shown but is no filter, `origin_country` ISO 3166 alpha-2, `weight_grams` 1 to 1,000,000; all optional. Search indexes brand and origin and filters and counts by brand. Size lists for the six categories that have none, and colours for food where they make sense. SKU: trimmed, `[A-Za-z0-9._-]{1,64}`, unique per seller when not empty. Limits for title 200, description 5,000, bundle title 120. An unknown category and a currency other than VND are refused. Custom text, SKU and bundle title are screened like the title. A variant image is a key of the upload service. The saved search keeps its filters, 200 characters, no duplicates.

**BE-COMMUNITY** (`community-codes-and-limits`): reasons of 5.2 for reviews and disputes; the seller of the order reads state, ruling and the buyer's reason code and words of a dispute, never pictures or a staff note (decision 11), with a scope check and a test for another seller; limits: question and answer 1,000, review comment 2,000, collection name 80, resolution 1,000; questions and answers pass the contact screen that review replies have; review pictures and dispute evidence are keys of the upload service, at most 5; "Khác" of a report needs a note. Erasing stays for ERASE.

**BE-GROWTH** (`growth-causes-and-codes`): bid limits and the referral age limit are readable and sent in the refusal; one reason per cause of msgweb-12; voucher code `[A-Z0-9]{3,32}` in the service and the table; a flash sale checks that the variant belongs to the listing; the CHECKs.

**BE-IDENTITY** (`identity-causes-and-codes`): the delivery phone follows the rule of the login, mobile numbers only, stored as +84, in the service and the table (decision 16); limits: street 200, name 80; two reasons for the staff refusals; the CHECKs. Order copies of an address keep working.

**BE-COMMS** (`comms-causes-and-codes`), for `chat`, `notification`, `shop`, `logistics`, `eval` and `ai`: reasons for the rules that a user can hit; the field of a wrong eval form as metadata; suspension reason and AI rejection reason of 5.2; shop name and tagline are screened; assistant message 1,000 characters and the last 10 turns; the chat payload has a shape per type or is refused; the CHECKs. The refusal contract test covers all Go services and turns red for a state or limit refusal without a reason; a case that no user can reach stands in a list with its cause. Write that test last, and list what the other packages still have to add.

### 5.4 Packages of R2

**WORDS** (`refusal-words`): labels per reason in `packages/web/contract/src/views/labels` (vi and en), a variant per reader where the advice differs, filled from the metadata. One function turns an error into words; the generic text stays for the unknown. The maps of buyer, seller, admin and shipping go. Words of the codes of 5.2 and of the new attributes. A test turns red for a reason with an app reader and no words. Does not touch the files of the other packages of R2.
**BUYER-SHELL** (`buyer-phone-shell`): decision 4; `BottomBar` for cart, checkout and product; one main action per checkout step on a phone; real links or nothing for the dead ones; 44 px in the shell. The chat bubble reads the height of the bar.
**LEGAL** (`notice-and-cookie-compact`): decision 5. The full text of both stays one tap away, and nothing is stored before a choice. Only the notice and consent files.
**SELLER-SHELL** (`seller-frames`): `WorkNav` with groups; a page for the products; `Table stack`, `Pagination`, `StatusTag`, `PageHeader` and `FilterBar` on all seller lists; a tab for cancelled orders.
**ADMIN-SHELL** (`admin-frames`): decision 7; `PageHeader` on every page; the overview in Vietnamese for staff, tools for engineers under their own heading and only where the address is configured; English left-overs.
**SHIPPING** (`shipping-frames`): the same parts for the shipping app.

### 5.5 Packages of R3

**BUYER-SCREENS** (`buyer-screens`): text sizes, touch sizes, `ConfirmDialog` and `ErrorState`, a dispute inside the card of its refund and addressed to the buyer.
**BUYER-FORMS** (`buyer-forms`): address, review with `FileUpload`, dispute with `ReasonField`, questions, saved search, collections, values from the backend in place of typed numbers, filter by brand, attributes on the product page.
**SELLER-FORMS** (`seller-forms`): listing form with attributes, `MoneyField`, focus on the first wrong field, warning for unsaved work in all six forms, one listing picker, limits with counters, one rule for messages.
**SELLER-MONEY** (`seller-money-screens`): dispute facts, cash paid after a ruling, `RefundQuote`, confirmation for approving, one look for states, the last account offered in the payout form.
**ADMIN-DECISIONS** (`admin-decisions`): `ConfirmDialog` with `ReasonField` and `RefundQuote` on each action of decision 3; moderation shows pictures, description and a link; KYC shows the documents on the page and approves after they were opened; evidence as pictures; a failed form keeps its input.
**ADMIN-LISTS** (`admin-lists`): `FilterBar`, `Table`, `Pagination`, `StatusTag`, `ErrorState` and a loading state on every list and queue.
**ERASE** (`erase-staff-notes`, decision 17): erasing an account empties staff notes about that person in orders, refunds, disputes, parcels and audit metadata; codes, actor and time stay. One merge commit.
**CHECKS** (`ui-checks`): the web checks refuse raw palette classes, raw `textarea` and `select`, `window.confirm`, a hand-made `h1`, a second money formatter and a direct `next/link` outside `ui`, each proved with a wrong sample. Runs after the others.

### 5.6 Packages between R1 and R2

R1 was merged on 2027-01-02 with `origin/main` (PRs 252 and 253). Three packages close what lies between its branches. They start with the R2 shells; WORDS starts when they are merged, and R3 after that.

**GLUE-REFUSALS** (`refusal-facts-and-limits`).
1. `TestEveryStateOrLimitRefusalHasAReason` turns green by giving the last refusals a reason or an allowed line with its cause, and by removing the stale lines.
2. Each row of `contracts/testdata/refusal-reasons.json` gets `metadata`, the list of the keys a client may see. A contract test reads the services and fails when a service sends a key the row does not name, or the row names a key no service sends. `publicMetadataKeys` of the gateway comes from this table or is tested against it in both directions: R1 sends many facts of order, payment, listing, promotion, referral, identity and verification that the gateway drops today. A key with an internal fact (an id of another person, a staff note) is never public; name each such key in the report.
3. `contracts/testdata/field-limits.json` holds the limits that a form needs (`context.field`: min, max, unit characters, digits or VND), with one test per service that compares it with the Go constant, and `packages/web/contract` exports it as typed constants. It takes in `payment-limits.json`.
4. The two copies of `textcheck` become one package in `packages/go/pkg`.

**GLUE-MONEY** (`ruled-cash-and-cancel-words`).
1. Task 2.10 of `order-causes-and-codes`: payment opens the cash debt on `UndoMoneyRepeated` with `SELLER_SAYS_PAID` and `cash_ruled`, and the nightly comparison expects the debt at `SELLER_OWES_RULED` and at `SELLER_SAYS_PAID` when `cash_ruled`. Tests, scenarios, `docs/runbooks/reconciliation.md`, and the delta of the requirement "The end of the cash closes the debt for good" with its property test.
2. Finding `buyer-cancel-reason`: its own cancel reason for a wrong address, in the contract, the CHECK, the web words and the picker.
3. The voucher quote of order passes the minimum spend of a refused voucher on to the buyer.

**GLUE-UPLOADS** (`buyer-picture-uploads`). A buyer can upload review pictures and dispute evidence; today no upload route accepts a buyer. engagement answers a signed upload address per picture (JPEG, PNG or WebP, 5 MiB, at most 5 per form), by the pattern of verification for private documents and of shop for public pictures. Two buckets: review pictures are readable by object only, with no listing of the bucket; dispute evidence is private and is read through short signed links by the claimant and by staff with `dispute.view`, never by the seller (decision 11). A key is accepted only from the person who got it, for the purpose it was given for, and after the object exists with an allowed type and size. Erasing an account deletes the objects whose keys it empties today. Compose, the charts of every environment, the gateway route with its scope, limits and reasons come with it.

### 5.7 Hand-over to R2 and R3

What the reports of R1 leave to a later package. Each package does its own lines.

- **WORDS**: every row of `refusal-reasons.json` with an app reader and no words, and the rows with audience `none` that `openspec/changes/listing-attributes-and-causes/design.md` gives to an app. `VOUCHER_NOT_DELETABLE` and `VOUCHER_NOT_SAVABLE` are gone: `apps/admin/src/lib/gateway/vouchers.ts` and `apps/buyer/src/features/voucher/actions.test.ts` still name them. `RETURN_WINDOW_CLOSED` has "15 ngày" typed in. The codes of 5.2, brands apart.
- **BUYER-SHELL**: `BuyBar`, `MobileSummaryBar`, `ConsentBanner` and the header move to the layer scale of the tokens.
- **SELLER-SHELL**: `WorkNav` needs `foldedFooter` (the small logout) and `countLabel: "chưa đọc"`.
- **BUYER-FORMS**: dispute and review send keys and a reason code, show pictures by the addresses of GLUE-UPLOADS; a saved search keeps its filters; brand names come from `ListBrands`; address limits 80 and 200, mobile numbers only; a cart line whose variant is gone (`VARIANT_REQUIRED`, `VARIANT_UNKNOWN`) is marked by `cart_item_id`.
- **SELLER-FORMS**: `UpdateListing` replaces brand, origin and weight, so the form always sends them. Voucher codes are `[A-Z0-9]{3,32}`.
- **SELLER-MONEY**: `account_of_payout_id` and `last_account`; cash paid after a ruling.
- **ADMIN-DECISIONS**: these calls are refused until the screen sends a code: hide and show a review, suspend a shop, goodwill refund, close a cash claim or a hold, refund paid by hand, reject an AI answer. The saga view reads `detail_code`. `ViewQuote` of admin lacks channel, shipping and the platform voucher. The voucher form allows `_` and `-`. The eval form reads `field` from the metadata. The e2e steps of these screens pick a code.
- **All R3 packages with a form**: a screen that puts `ReasonField` into `ConfirmDialog` passes `disabled` until it is complete; `MoneyField` reports a pasted amount through `onValueChange` only, so the unsaved state reads that; limits come from the constants of GLUE-REFUSALS. Error toasts (`toast.error`, 78 lines) become a message in place.
- **CHECKS**: the pattern `formatPrice` in `no-own-rules.test.ts` matches nothing any more.
- **ERASE**: `provider_refunds.note` is not emptied today.

### 5.8 Hand-over of R2

R2 without LEGAL was merged on 2027-01-02. R3 runs in two parts: first WORDS, BUYER-SCREENS, ADMIN-LISTS and ERASE; then BUYER-FORMS, SELLER-FORMS, SELLER-MONEY and ADMIN-DECISIONS on top of them; CHECKS last. Each package does its own lines.

- **WORDS**: the six reasons `PICTURE_*` of engagement; `names each refused payout` in `apps/seller/src/features/seller/actions.test.ts` is red for a missing text; keep the phrase `VOUCHER_MIN_SPEND`; `eval` has no handler in admin. The voucher dialog that asks promotion directly shows the minimum spend too. Words of a limit take the number from the metadata, now that the gateway lets it through.
- **BUYER-SCREENS**: the small controls `FavoriteButton`, `ChatView`, `AssistantChatView`, `AddBundleButton`, `LoyaltyWidget`, `FollowSellerButton`. `SearchBar` switches to its wide form at `lg`, not at `md`, with its test and the sentence of the spec. The default height before hydration in `packages/web/config/src/shop.css` is near the real bars (111 to 139 px). `CheckoutPending` goes back to idle when the form unmounts or the path leaves the checkout. `Thử lại` of `PlaceOrderForm` moves focus to the visible button on a phone. The header of a signed-in buyer at 1024 px stays on one utility line.
- **BUYER-FORMS**: the picture upload is a `PUT` with the exact type and size and the header `If-None-Match: *`; the CSP of the app and the CORS of the store allow it in compose, dev and staging; evidence links live 5 minutes. `createDispute` sends a reason code, and `disputes.test.ts` is red until its expectation follows. The cancel dialog sends the code, not the Vietnamese label.
- **SELLER-FORMS**: the featured limit comes from the plan entitlement or from `limit` of `PLAN_FEATURED_LIMIT`; it is not in `FIELD_LIMITS`. Typed limits in the forms are replaced by `FIELD_LIMITS`. Quick actions of the overview link to the product list; unused icons of `features/seller/nav.tsx` go.
- **ADMIN-LISTS**: the description of `/admin/cockpit` says goods value, not revenue. In the shipping app: the clear link and the chosen state stay visible in the scrolling filter row on a phone, the sign-in on a parcel page keeps `from`, and the back link of a parcel opened on the incidents page goes back there.
- **CHECKS**: `apps/shipping` `OverviewView` imports `next/link` directly. `features/order/OrderStatusBadge.tsx` of seller is used by no screen.
- **PR text**: first-party statistics run without consent as before, while the new sentence of the cookie box speaks of cookies only (legal owner); dev sets no address for the engineer tools; the unused `contexts/shop/shop/internal/textcheck` waits for a deletion by hand.

### 5.9 Pictures of a hidden review

Owner decision of 2027-01-02: hiding a review moves its pictures to a private bucket. Package **HIDE-PICTURES** extends the open change `buyer-picture-uploads`, whose non-goal and threat row about this go.

1. A third bucket, private and encrypted as `dispute-evidence` is, in compose, in the charts and values of every environment and in the settings of engagement. The store client gets a server-side copy between two buckets of the service; the copy source is a signed header.
2. The database decides, the store follows. A review keeps in a column where its pictures are; where they should be follows from `hidden_at`. Hiding and showing commit first and then move the pictures at once. A move that fails does not undo the decision of staff: a periodic job finds the reviews whose two values differ (partial index), moves them and can be repeated at every step. One lock per review, so that hide, show and the job do not cross.
3. Hide: copy to the private bucket, delete the public object, then write the column. Show again: copy to the public bucket, write the column, then delete the private object. No step loses the only copy.
4. An upload address lives 10 minutes and writes only while the key is free, so the owner could fill the public key again after a hide. The sweep of an expired grant deletes the public object when the pictures of that review are private.
5. `ListReviews` gives no link for pictures that are not public yet. `ListHiddenReviews`, which only staff may call, gives signed links of 5 minutes for private pictures. No signed link goes into a log.
6. Check what else keeps a copy of a public picture (image optimiser of the buyer app, cache headers of the store, a search document, an event) and bound or name it.
7. The sweep and the erasure of an account know the third bucket.

### 5.10 Hand-over of the first part of R3

WORDS, BUYER-SCREENS and ADMIN-LISTS were merged on 2027-01-02. ERASE is approved and waits for the end.

- **WORDS-CHECK** (extends `refusal-words`): three review rounds of WORDS each found advice that the service contradicts, because the words came from the names of the reasons. Every row of `refusal-reasons.json` is compared with the code that raises it, in parts by domain: when it is raised, what each metadata value means (also 0 and missing), what the reader can really do next, and for which reader. Then the rows are fixed once. The four findings of round 3 (`PLAN_LISTING_LIMIT`, `AD_BUDGET_SPENT`, `PLAN_FEATURED_LIMIT` with 0, `TOO_MANY_LINES`) are part of it.
- **Spelling**: "Hủy" everywhere, not "Huỷ" (money-12). Each package does the files it touches; CHECKS does the rest and refuses the other form.
- **Words of an error**: a form shows `errorText` or `refusalText` of `@fe-platform/contract/views/refusals`; numbers in the sentences of a form's own check come from `FIELD_LIMITS` or from the backend (msgweb-05).
- **BUYER-FORMS**: cancel order and delete account use `ConfirmDialog`; the remaining `toast.error` lines of the app become a message in place.
- **ADMIN-DECISIONS**: the sections of the customer detail page offer a retry on a failed read; the duplicate staff account shows the words of the contract; the next link of the moderation queue keeps the answer cursor when the read of answers failed.
- **SELLER-MONEY**: states of wallet entries are tags.
- **CHECKS**: one place for the sentences about permission, session and connection, which the apps still copy (msgweb-10, msgweb-11).

### 5.11 Notes about a reporter (ERASE, part 2)

Owner decision of 2027-01-02: when a reporter deletes the account, the note of staff on that report is emptied in the audit log too, as decision 17 says. The audit log may keep the id of the reporter for this purpose alone. This changes the rule of `report-resolution` that no `reporter_id` is in the audit metadata.

1. `report.resolve` names the reporter for the erasure, apart from the seller, so that a reader of the code sees the purpose.
2. Nobody can read it: no answer of the audit service, no admin screen, no export and no log shows that id or that an entry holds one. The seller never learns who reported.
3. The erasure of the reporter empties the note and removes that id from the entry. Code, actor, time and the seller stay. The erasure of the seller works as before.
4. The id lives no longer in the audit log than in `reports`: what the sweep of closed reports removes after its term, a job of audit removes after the same term.
5. The spec, the data classification, the audit key table and the questions to the DPO say so.

### 5.12 CHECKS and the rest of R3

BUYER-FORMS, SELLER-FORMS, SELLER-MONEY, ADMIN-DECISIONS, WORDS-CHECK and HIDE-PICTURES were merged on 2027-01-02. Two last packages run one after the other on one branch, LEFTOVERS first.

**LEFTOVERS** (no change of its own; each fix goes into the delta of the change it belongs to):
1. `EscalateDisputeModal` and every other form that catches the throw of a server action lets the control errors of Next pass (`unstable_rethrow`).
2. The e2e step `review_with_picture` waits for `[data-upload="done"]` before it sends.
3. A row of the saved searches and the name of its delete button tell its filters apart.
4. The leave guard of the seller listing form is off after a successful create; a variant row that will not be sent is marked before the save.
5. `SELLER_OWES_RULED_SELLER` names the same end of the hold as the card, and the step "Đã trả", in vi and en.
6. engagement signs an evidence link with `response-cache-control=no-store`, as verification does, and so do the links of hidden reviews; the staff page and the buyer's page remove or renew a picture when its link has ended.
7. The test 'reloads the list when the refund is %s' gets a name that says what it asserts, with its references.
8. Permission, session and connection sentences come from one place in `packages/web/contract` (msgweb-10, msgweb-11).
9. `apps/admin` still draws a raw `textarea` or `select` in `CreateBatchForm`, `LabelTask` and the review filter form; `features/order/OrderStatusBadge.tsx` of seller is used by no screen.
10. The remaining `toast.error` lines of seller and admin become a message in place, except where the row that holds the message is gone after the reload.

**CHECKS** as in 5.5, with "Hủy" as the only spelling. It fixes the remaining places that its rules find.


### 5.13 Seen on a running system

On 2027-01-02 the branch ran as the feature environment `uisys`, and every main page was opened signed in at 375x812 and 1280x800. Package **SEEN**:

1. `/account/security` of buyer at 375 px: React error 418 (the server markup differs from the client) and then `Cannot read properties of null (reading 'parentNode')`. Find the cause with a development build, prove it with a test, and look for the same pattern on other pages.
2. The order table of seller at 1280 px cuts its last column and the button "Giao cho Chuồn Chuồn". No table hides an action at 1024 or 1280 px.
3. The stacked order row shows the label "Chọn" with nothing beside it when the order cannot be chosen; a finished order still shows "Hạn gửi".
4. Pages of admin have different side and top padding (`cockpit` and `vouchers` against `orders`, `disputes`, `returns`, `kyc`): one frame gives it, no page adds its own.
5. The overview of shipping draws a card inside a card for each number.
6. Staff read "Prometheus không khả dụng": say what is missing in plain words; the name stays under the heading for engineers.
7. The checkout has no level-1 heading.
8. "Xoá" and "Xóa" are both in use, and so are other words with the accent on either vowel (`oá/óa`, `oà/òa`, `uý/úy`): one form, as with "Hủy", and the check refuses the other.

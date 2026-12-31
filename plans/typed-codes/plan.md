# Typed codes: codes are enums, words are values

Status: APPROVED by the owner on 2026-12-31, all packages C1 to C7 ("đợi bên kia chốt r làm hết"). STARTED on 2026-12-31: the owner approved the money design that day. Details: [packages.md](packages.md). Read-only audit of `origin/main` at `8dfcc8dcd`: six readers reported 94 findings, two reviewers opened the
code; 93 hold, 1 was refuted. Several findings describe one defect from two sides, so 94 is not a number of defects. Nothing was run.

## Rule

1. The proto declares every fixed set as an enum. A new `string status|state|type|kind|reason|role|decision|source` needs an entry in an allow list with a reason.
2. A database stores the enum name in the form of `packages/go/pkg/enumtext`, or the number where it does so today. Go SQL takes it from a constant, never from a typed number or word.
   CHECK constraints and partial indexes in migrations may repeat the value; SQL has no enum of ours.
3. Services send a code and parameters. They do not build, send or store a sentence. Free text exists only as a note a person typed or text a model wrote.
4. The web has one table per enum and language, `Record<Enum, string>`, in `packages/web/contract/src/views`. An unknown value reads "unknown" and never as a normal state.
5. Nothing decides by a sentence.

Already right and to be copied: `CancelReason`, `VoucherRefusal`, the audit catalogue, `payout-banks.json` with its test, `order/internal/store/lifecycle.go:105-122` (constants bound as parameters),
`packages/web/contract/src/views/reports.ts:31` (unknown stays unknown).

## Wrong today

| # | What | Where |
|---|---|---|
| 1 | The suggested reply of the seller chat is picked by substrings without accents: "tính năng" gets the reply on height and weight, "có sản phẩm" the one on stock | `contexts/ai/ai/app/modules/business/ai_assistant/copilot.py:104-173` |
| 2 | A voucher with no uses left reads "Đang chạy" for the seller; admin knows "exhausted" | `apps/seller/src/lib/gateway/promotion-marketing.ts:63,88`, `apps/admin/src/features/vouchers/domain/voucherFormat.ts:35` |
| 3 | Stored share titles name a real brand and its image host | `contexts/growth/referral/internal/sharelink/sharelink.go:187-189` |
| 4 | Staff read raw codes: account status reason, health of services, tracking quality, provider error | `apps/admin/src/features/admin/UsersView.tsx:267`, `CustomerView.tsx:93`, `TrackingQualityPanel.tsx:105-128`, `RefundsView.tsx:66` |
| 5 | COMPLETED reads "Đã hoàn thành", "Đã giao" or "Hoàn thành" by screen | five tables, W7 of the audit |

## Will go wrong at the next change

- Flash sale refusal and `XU_SHORT`: `order` decides by its own copy of a word of `promotion` (`flashprice.go:32,270`, `xu.go:22,81`).
- Payment repeats the sets "settled" (3 times) and "taken back from the seller" (2 times) in SQL (`settlement.go:113,279`, `reconcile.go:68,88`, `ledger.go:286`). Wave 3 of logistics adds ledger types, so this comes first.
- Payment decides whether an account was erased by comparing with "Đã xóa" (`payout_queue.go:54`).
- Six web mappings turn an unknown value into a normal one: unknown shop = active, unknown KYC = pending (`views/shops.ts:52`, `apps/admin/src/lib/gateway/kyc.ts:60`).
- Cash on delivery counts method 0 in four queries and not in others.

## Size

| Class | Counted places |
|---|---|
| Raw numbers or words in Go SQL and logic | payment 53, order 34, listing 76, referral, identity, promotion, verification about 85, analytics 51, eval about 92, gateway 34 |
| Sentences made by services | notifications about 59 lines (21 titles), AI about 78, saga view 21, plans 18, categories 8, mails 2 |
| Free strings with a fixed set in the contract | about 20 fields |
| Enums with several label tables in the web | 15 sets, 36 tables |

## Packages

| Package | Content | Order |
|---|---|---|
| C1 contract | Enums `ReturnReason`, `FlashSaleRefusal`, `UserStatusReason`, `KycDecision`, `TrackingHealth`, `TrackingIssue`, `NotificationCode` with parameters; the refusal table covers every service; the descriptor test of rule 1 | first, alone |
| C2 wrong today | The five rows above | with C1 merged |
| C3 order SQL | Constants bound as parameters; the shared sets once; a test that refuses a raw status in SQL text of a store | before wave 1 of logistics |
| C4 other Go services | Typed `ListingStatus`, then referral, identity, promotion, analytics, gateway; the test of C3 covers them | parallel |
| C5 texts out of services | Notifications store code and parameters and the apps write the text; saga details, plan bullets, share previews, quick replies, erase masks become codes or flags; mails keep a server table by language and purpose | after C1 |
| C6 one table per enum | Label tables move to `packages/web/contract/src/views/labels/vi.ts` and `en.ts`; mappers return codes; a test walks every enum in both languages | after C1 |
| C7 AI and eval | Constants in eval; review aspects and follow-ups as codes. Answers written by a model stay text | last |

**Payment is not in these packages.** The owner gave its findings to the session that designs the money flows (worktree `agora-money-design`, 2026-12-31). C1 leaves `payment.proto` alone, and C2 leaves the
provider error of `RefundsView.tsx` to that session. The guard test of C3 covers `payment` once that work is merged.

Left out: translating page copy that belongs to no code, a language switch on screen, tag and category names in a second language, permission scopes, outbox states, e2e literals.
Logistics replaces `shipment.go`, its checkpoints, carrier strings and the message of the fee, so no package here touches them.

## Agreed with the money design (2026-12-31, provisional: that design is a draft)

Design: `agora-money-design/plans/money-flows/plan.md` and its ADR-0029. Who builds first is its open question D9 to the owner.

- Owner, 2026-12-31: "theo bên họ hết nha". Where the plans meet, the money design wins. Its order is M1 to M4, logistics wave 1, then the rest.
- Proposed place of the packages: C2, C4, C7 and the enums and label tables that no money step touches run beside M1 to M4; C3 covers what is left of the `order` SQL after M4; C5 and M5 are one piece of work.
- `NotificationCode` with typed parameters (C5) is the one mechanism for notices; the stages of the money flows become entries in it.
- Both designs edit `order` (`return.go`, `cod_return.go`, `direct_refund.go`, `returns_closed.go`, `order_status.go`, `cancel.go`, `xu.go` and five event files), the protos of order, payment, engagement, promotion and listing,
  `notification/internal/events/order.go`, and `views/orders.ts`, `views/payment.ts`. C1, C3, C5 and C6 leave these to the money steps first.
- Logistics agrees on the timer from delivery, the cancel from SHIPPED and the refund after the goods are back.

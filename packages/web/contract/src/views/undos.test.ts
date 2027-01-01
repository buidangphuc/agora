import { Timestamp } from "@bufbuild/protobuf";
import { proto3 } from "@bufbuild/protobuf";
import { afterEach, describe, expect, it } from "vitest";

import { NotificationCode } from "../generated/platform/notification/v1/notification_pb";
import {
  OrderUndo,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  UndoAction,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
  UndoStockState,
} from "../generated/platform/order/v1/order_pb";
import {
  PaymentMethod,
  UndoBookingState,
  UndoRefusal,
} from "../generated/platform/payment/v1/payment_pb";
import { en } from "./labels/en";
import { vi } from "./labels/vi";
import { noticeText } from "./notifications";
import {
  type UndoReader,
  type ViewUndo,
  chargeText,
  lineText,
  mapUndo,
  undoBadge,
  undoFacts,
  undoSentence,
  undoTitle,
} from "./undos";

const LANGUAGES = ["vi", "en"] as const;
const READERS: UndoReader[] = ["buyer", "seller", "staff"];
const STAGES = proto3
  .getEnumType(UndoStage)
  .values.map((v) => v.no as UndoStage)
  .filter((no) => no !== UndoStage.UNSPECIFIED);
const ARRIVAL =
  /đã về|đã hoàn xong|\barrived\b|\breached\b|refunded .*in full/i;
const AMOUNT = /\d[\d.,]*đ/;
const UNREAD = "Chưa đọc được trạng thái này.";

const undo = (over: Partial<ViewUndo> = {}): ViewUndo => ({
  ...mapUndo(new OrderUndo()),
  key: "u1",
  undoId: "u1",
  returnId: "r1",
  orderId: "o1",
  kind: UndoKind.RETURN,
  stage: UndoStage.REFUND_BOOKING,
  channel: UndoChannel.PROVIDER,
  borneBy: UndoBearer.SELLER,
  deadlineAt: "2026-11-02T17:00:00.000Z",
  asked: 80000,
  money: 75290,
  xu: 7106,
  rejectReason: ReturnRejectReason.GOODS_USED,
  returnReason: ReturnReason.DAMAGED,
  refusal: UndoRefusal.ABOVE_RECEIPT,
  ...over,
});

const everything = (u: ViewUndo, reader: UndoReader, method: PaymentMethod) =>
  [undoSentence(u, reader, method), ...undoFacts(u, reader)].join(" ");

describe("words of an undo", () => {
  it.each(LANGUAGES)(
    "writes every stage for every reader in %s",
    (language) => {
      for (const reader of READERS) {
        const texts = STAGES.map((stage) =>
          undoSentence(
            undo({ stage }),
            reader,
            PaymentMethod.MOCK_MOMO,
            language,
          ),
        );
        for (const text of texts) {
          expect(text).not.toMatch(/\{|\}/);
          expect(text).not.toBe("");
        }
        const cancelled = [
          UndoStage.RETURN_CLOSED,
          UndoStage.UNDO_DONE,
          UndoStage.CASH_CLOSED,
          UndoStage.CANCELLED_ALREADY_REFUNDED,
        ];
        const own = texts.filter((_, i) => !cancelled.includes(STAGES[i]));
        expect(new Set(own).size).toBe(own.length);
      }
      const table = language === "vi" ? vi : en;
      const other = language === "vi" ? en : vi;
      for (const set of [
        "undoStageBuyer",
        "undoStageSeller",
        "undoStageStaff",
      ] as const) {
        for (const [name, text] of Object.entries(table[set])) {
          const names = (t: string) => (t.match(/\{\w+\}/g) ?? []).sort();
          expect(names(text), name).toEqual(
            names((other[set] as Record<string, string>)[name]),
          );
        }
      }
    },
  );

  it("leaves out a phrase without a value", () => {
    const write = (over: Partial<ViewUndo>, reader: UndoReader = "buyer") =>
      undoSentence(undo(over), reader, PaymentMethod.MOCK_MOMO);
    const open = {
      stage: UndoStage.RETURN_WAITING_SELLER,
      deadlineAt: "",
    };
    expect(write(open)).toBe("Đã gửi yêu cầu. Đang chờ người bán trả lời.");
    expect(write(open, "staff")).toBe(
      "Người bán chưa trả lời. Hạn trả lời chưa có.",
    );
    const unknown = undo({
      stage: UndoStage.REFUND_SCHEDULED,
      undoId: "",
      deadlineAt: "",
      partsUnknown: true,
      money: 0,
      xu: 0,
    });
    expect(undoSentence(unknown, "buyer", PaymentMethod.COD)).toBe(
      "Yêu cầu đã được chấp nhận. Khoản hoàn được chốt.",
    );
    const facts = undoFacts(unknown, "buyer");
    expect(facts).toContain("Chưa tính được số tiền hoàn.");
    expect(facts.join(" ")).not.toMatch(AMOUNT);
  });

  it("reads an unknown stage as unknown", () => {
    const stage = 99 as UndoStage;
    for (const reader of READERS) {
      expect(undoSentence(undo({ stage }), reader, PaymentMethod.COD)).toBe(
        UNREAD,
      );
      expect(
        undoSentence(
          undo({ stage: UndoStage.UNSPECIFIED }),
          reader,
          PaymentMethod.COD,
        ),
      ).toBe(UNREAD);
    }
    expect(undoBadge(stage)).toBe("Không xác định");
    expect(undoBadge(UndoStage.MONEY_PAID)).toBe("Tiền đã về");
  });

  it("says that money arrived only when it did", () => {
    for (const language of LANGUAGES) {
      for (const stage of STAGES) {
        for (const reader of READERS) {
          for (const paidByHand of [false, true]) {
            for (const xuReturned of [false, true]) {
              const u = undo({ stage, paidByHand, xuReturned, sellerNet: -1 });
              const text = [
                undoSentence(u, reader, PaymentMethod.MOCK_BANK, language),
                ...undoFacts(u, reader, language),
              ].join(" ");
              if (stage !== UndoStage.MONEY_PAID)
                expect(text, `${UndoStage[stage]} ${reader}`).not.toMatch(
                  ARRIVAL,
                );
            }
          }
        }
        if (stage !== UndoStage.MONEY_PAID)
          expect(undoBadge(stage, language)).not.toMatch(ARRIVAL);
      }
    }
    const params = {
      orderId: "o1",
      amount: "75290",
      previousAmount: "80000",
      xu: "7106",
      deadline: "2026-11-02T17:00:00.000Z",
      cancelReason: "PARCEL_RETURNED",
      undoKind: "GOODWILL",
      returnReason: "DAMAGED",
      rejectReason: "GOODS_USED",
      paymentMethod: "MOCK_MOMO",
      listingTitle: "Áo",
      senderName: "an",
      messageExcerpt: "chào",
      stock: 1,
      moderationReason: "SCAM",
      trackingCode: "CC1",
      parcelReason: "NO_ANSWER",
    };
    const arrived = [
      "REFUND_ARRIVED_BUYER",
      "REFUND_PAID_BY_HAND_BUYER",
      "UNMATCHED_MONEY_ARRIVED_BUYER",
    ];
    for (const language of LANGUAGES) {
      for (const code of Object.values(NotificationCode)) {
        if (typeof code !== "string" || arrived.includes(code)) continue;
        const text = noticeText({ code, params }, language);
        expect(`${text.title} ${text.body}`, code).not.toMatch(ARRIVAL);
      }
      const returned = noticeText(
        { code: "UNMATCHED_MONEY_ARRIVED_BUYER", params },
        language,
      );
      expect(returned.body).toMatch(ARRIVAL);
    }
    expect(
      undoSentence(
        undo({ stage: UndoStage.MONEY_PAID }),
        "buyer",
        PaymentMethod.MOCK_BANK,
      ),
    ).toBe("75.290đ đã về tài khoản ngân hàng của bạn.");
  });

  it("an unpaid cancel names only the xu", () => {
    const cancel = undo({
      kind: UndoKind.CANCEL,
      stage: UndoStage.CANCELLED_NOT_COLLECTED,
      channel: UndoChannel.NONE,
      money: 0,
      xu: 5000,
      asked: 0,
    });
    const cash = everything(cancel, "buyer", PaymentMethod.COD);
    expect(cash).toBe(
      "Đơn đã hủy. Bạn chưa bị thu tiền. 5.000 xu sẽ về tài khoản xu của bạn.",
    );
    const online = everything(cancel, "buyer", PaymentMethod.MOCK_MOMO);
    expect(online).toContain("Agora chưa nhận được thanh toán.");
    expect(online).not.toContain("chưa bị thu");
    expect(online).toContain("5.000 xu");
    expect(`${cash} ${online}`).not.toMatch(AMOUNT);
    expect(chargeText(UndoChannel.NONE, PaymentMethod.NOT_NEEDED)).toBe(
      "Bạn chưa bị thu tiền.",
    );
  });

  it("a cancel after a full refund does not deny the payment", () => {
    const cancel = undo({
      kind: UndoKind.CANCEL,
      stage: UndoStage.CANCELLED_ALREADY_REFUNDED,
      money: 0,
      xu: 0,
      asked: 0,
    });
    for (const reader of READERS) {
      const text = everything(cancel, reader, PaymentMethod.MOCK_MOMO);
      expect(text).toContain("đã được chấp nhận hoàn trước đó");
      expect(text).not.toMatch(/chưa bị thu|chưa nhận được/);
      expect(text).not.toMatch(ARRIVAL);
      expect(text).not.toMatch(AMOUNT);
    }
  });

  it("money paid by hand names no payment method", () => {
    const paid = (paidByHand: boolean) =>
      undo({ stage: UndoStage.MONEY_PAID, paidByHand, xu: 0 });
    expect(undoSentence(paid(false), "buyer", PaymentMethod.MOCK_MOMO)).toBe(
      "75.290đ đã về ví điện tử của bạn.",
    );
    expect(undoSentence(paid(true), "buyer", PaymentMethod.MOCK_MOMO)).toBe(
      "75.290đ đã được Agora chuyển khoản cho bạn.",
    );
    for (const reader of READERS)
      expect(
        everything(paid(true), reader, PaymentMethod.MOCK_MOMO),
      ).not.toMatch(/ví điện tử/);
  });

  it("the seller reads what left the wallet", () => {
    const left = "Ví đã trừ 17.483đ.";
    const cash = [
      UndoStage.SELLER_OWES_CASH,
      UndoStage.SELLER_SAYS_PAID,
      UndoStage.SELLER_OWES_RULED,
      UndoStage.CASH_CLOSED,
      UndoStage.UNDO_DONE,
    ];
    const booked = [
      ...cash.map((stage) => undo({ stage, channel: UndoChannel.SELLER_CASH })),
      undo({ stage: UndoStage.UNDO_DONE, money: 0 }),
      undo({ stage: UndoStage.MONEY_ON_THE_WAY }),
    ];
    for (const u of booked) {
      const net = { ...u, sellerNet: -17483 };
      expect(undoFacts(net, "seller")).toContain(left);
      expect(undoFacts(net, "buyer").join(" ")).not.toContain("Ví ");
      expect(
        undoFacts({ ...u, sellerNet: 0 }, "seller").join(" "),
      ).not.toContain("Ví ");
    }
    const lost = undo({
      kind: UndoKind.CANCEL,
      stage: UndoStage.CANCELLED_NOT_COLLECTED,
      channel: UndoChannel.NONE,
      borneBy: UndoBearer.AGORA,
      money: 0,
      xu: 0,
      asked: 0,
      sellerNet: 300000,
    });
    expect(undoFacts(lost, "seller")).toContain("Ví được cộng 300.000đ.");
    expect(undoFacts(lost, "seller").join(" ")).not.toContain("Agora chịu");
    expect(undoFacts(lost, "buyer").join(" ")).not.toContain("Ví ");
    expect(undoFacts(undo({ borneBy: UndoBearer.AGORA }), "staff")).toContain(
      "Agora chịu khoản hoàn này.",
    );
    for (const stage of [
      UndoStage.CANCELLED_NOT_COLLECTED,
      UndoStage.CANCELLED_ALREADY_REFUNDED,
    ]) {
      const nothing = undo({
        kind: UndoKind.CANCEL,
        stage,
        borneBy: UndoBearer.AGORA,
        money: 0,
        xu: 0,
        asked: 0,
      });
      for (const reader of ["seller", "staff"] as const) {
        expect(undoFacts(nothing, reader).join(" ")).not.toContain(
          "Agora chịu",
        );
      }
    }
  });

  it("staff read a booking that the stage hides", () => {
    const hidden = [
      UndoStage.SELLER_OWES_CASH,
      UndoStage.CANCELLED_NOT_COLLECTED,
      UndoStage.CANCELLED_ALREADY_REFUNDED,
    ];
    for (const stage of hidden) {
      const refused = undo({
        stage,
        bookingState: UndoBookingState.REFUSED,
      });
      const waiting = undo({
        stage,
        bookingState: UndoBookingState.WAITING,
      });
      expect(undoFacts(refused, "staff")).toContain(
        "Thanh toán từ chối ghi sổ: vượt số tiền đã nhận.",
      );
      expect(undoFacts(waiting, "staff")).toContain(
        "Đang chờ thanh toán ghi sổ.",
      );
      for (const reader of ["buyer", "seller"] as const) {
        const text = [
          ...undoFacts(refused, reader),
          ...undoFacts(waiting, reader),
        ];
        expect(text.join(" ")).not.toMatch(/ghi sổ/);
      }
    }
  });

  describe("time zones", () => {
    const zone = process.env.TZ;
    afterEach(() => {
      process.env.TZ = zone;
    });

    it("writes a deadline in Vietnam time", () => {
      for (const tz of ["UTC", "America/Los_Angeles"]) {
        process.env.TZ = tz;
        const text = undoSentence(
          undo({ stage: UndoStage.RETURN_WAITING_SELLER }),
          "buyer",
          PaymentMethod.COD,
        );
        expect(text).toContain("trước 00:00:00 3/11/2026.");
      }
    });
  });

  it("says what was accepted below what was asked", () => {
    expect(undoFacts(undo({ asked: 90000 }), "buyer")).toContain(
      "Yêu cầu 90.000đ, chấp nhận 82.396đ vì phần còn lại của đơn không đủ.",
    );
    expect(
      undoFacts(undo({ asked: 90000, undoId: "" }), "buyer").join(" "),
    ).not.toContain("Yêu cầu 90");
    expect(undoFacts(undo({ channel: UndoChannel.NONE }), "buyer")).toContain(
      "Tiền đến sau khi đơn đã hủy nên được trả lại đủ.",
    );
    expect(undoFacts(undo({ xuReturned: true }), "buyer")).toContain(
      "7.106 xu đã được trả vào tài khoản xu của bạn.",
    );
  });

  it("maps an undo of the contract", () => {
    const at = Timestamp.fromDate(new Date("2026-11-02T17:00:00Z"));
    const view = mapUndo(
      new OrderUndo({
        returnId: "r1",
        orderId: "o1",
        stage: UndoStage.REFUND_SCHEDULED,
        deadlineAt: at,
        askedValue: 5n,
        money: 3n,
        xu: 2n,
        sellerNet: -4n,
        allowedActions: [UndoAction.REJECT],
        returnKind: ReturnKind.GOODS,
        stockState: UndoStockState.OWED,
        shippingValue: 1n,
        lines: [
          {
            orderItemId: "i1",
            title: "Áo thun",
            variantName: "Đỏ",
            quantity: 2,
            goodsValue: 4n,
            restockQuantity: 0,
          },
          { orderItemId: "i2", quantity: 1 },
        ],
      }),
    );
    expect(view.lines).toEqual([
      {
        orderItemId: "i1",
        title: "Áo thun",
        variantName: "Đỏ",
        quantity: 2,
        goodsValue: 4,
        restock: 0,
      },
      {
        orderItemId: "i2",
        title: "",
        variantName: "",
        quantity: 1,
        goodsValue: 0,
        restock: null,
      },
    ]);
    expect(view.lines.map((line) => lineText(line))).toEqual([
      "Áo thun (Đỏ) × 2",
      "1 sản phẩm",
    ]);
    expect(view).toMatchObject({
      returnKind: ReturnKind.GOODS,
      stockState: UndoStockState.OWED,
      shipping: 1,
      key: "r1",
      undoId: "",
      stage: UndoStage.REFUND_SCHEDULED,
      deadlineAt: "2026-11-02T17:00:00.000Z",
      openedAt: "",
      asked: 5,
      money: 3,
      xu: 2,
      sellerNet: -4,
      actions: [UndoAction.REJECT],
    });
  });

  it("names a claim by what comes back", () => {
    const goods = undo({ returnKind: ReturnKind.GOODS });
    const only = undo({ returnKind: ReturnKind.REFUND_ONLY });
    const goodwill = undo({
      kind: UndoKind.GOODWILL,
      returnKind: ReturnKind.UNSPECIFIED,
    });
    expect([only, goods, goodwill].map((u) => undoTitle(u))).toEqual([
      "Hoàn tiền, không trả hàng",
      "Trả hàng",
      "Hoàn tiền thiện chí",
    ]);
    expect(undoTitle(only, "en")).not.toMatch(/^Return/);
  });

  const stockFacts = (state: UndoStockState, reader: UndoReader) =>
    undoFacts(
      undo({
        returnKind: ReturnKind.GOODS,
        stockState: state,
        lines: [
          {
            orderItemId: "i1",
            title: "Áo",
            variantName: "",
            quantity: 2,
            goodsValue: 1,
            restock: state === UndoStockState.WAITING_SELLER ? null : 1,
          },
        ],
      }),
      reader,
    ).filter((fact) => /sản phẩm|bán lại/.test(fact));

  it("says that units are recorded only when they are", () => {
    const { WAITING_SELLER, OWED, RETURNED, WRITTEN_OFF, NONE } =
      UndoStockState;
    const states = [WAITING_SELLER, OWED, RETURNED, WRITTEN_OFF];
    const later = [
      ["1 sản phẩm đang được đưa lại vào kho."],
      ["1 sản phẩm đã được ghi nhận để bán lại."],
      ["Không có sản phẩm nào bán lại được."],
    ];
    expect(states.map((s) => stockFacts(s, "seller"))).toEqual([
      ["Khi nhận lại hàng, hãy báo bao nhiêu sản phẩm bán lại được."],
      ...later,
    ]);
    expect(states.map((s) => stockFacts(s, "staff"))).toEqual([
      ["Người bán chưa báo bao nhiêu sản phẩm bán lại được."],
      ...later,
    ]);
    for (const state of [...states, NONE]) {
      expect(stockFacts(state, "buyer")).toEqual([]);
    }
    for (const reader of READERS) {
      expect(stockFacts(99 as UndoStockState, reader)).toEqual([]);
    }
  });

  it("writes one unit in English without a plural", () => {
    const line = {
      orderItemId: "i1",
      title: "",
      variantName: "",
      quantity: 1,
      goodsValue: 1,
      restock: 1,
    };
    expect(lineText(line, "en")).toBe("Units: 1");
    const fact = (stockState: UndoStockState) =>
      undoFacts(
        undo({ returnKind: ReturnKind.GOODS, stockState, lines: [line] }),
        "seller",
        "en",
      );
    expect(fact(UndoStockState.OWED)).toContain(
      "Units going back into stock: 1.",
    );
    expect(fact(UndoStockState.RETURNED)).toContain(
      "Units recorded for sale again: 1.",
    );
  });

  it("names the shipping fee of a claim with goods", () => {
    const fee = "Trong đó có 32.000đ phí vận chuyển.";
    for (const reader of READERS) {
      expect(undoFacts(undo({ shipping: 32000 }), reader)).toContain(fee);
      for (const stage of [
        UndoStage.RETURN_REJECTED,
        UndoStage.RETURN_CLOSED,
      ]) {
        expect(
          undoFacts(undo({ shipping: 32000, stage }), reader),
        ).not.toContain(fee);
      }
      expect(undoFacts(undo(), reader).join(" ")).not.toContain("vận chuyển");
    }
  });

  it("names no shipping fee of money that was not collected", () => {
    const unpaid = {
      kind: UndoKind.CANCEL,
      stage: UndoStage.CANCELLED_NOT_COLLECTED,
      channel: UndoChannel.NONE,
      money: 0,
      shipping: 32000,
    };
    for (const reader of READERS) {
      for (const xu of [0, 7106, 40000]) {
        expect(
          undoFacts(undo({ ...unpaid, xu }), reader).join(" "),
        ).not.toContain("vận chuyển");
      }
      expect(
        undoFacts(
          undo({ money: 10000, xu: 7106, shipping: 32000 }),
          reader,
        ).join(" "),
      ).not.toContain("vận chuyển");
      expect(
        undoFacts(
          undo({
            ...unpaid,
            stage: UndoStage.MONEY_ON_THE_WAY,
            money: 429000,
            xu: 0,
          }),
          reader,
        ),
      ).toContain("Trong đó có 32.000đ phí vận chuyển.");
    }
  });

  it("names the shipping fee right after the sentence with the whole refund", () => {
    expect(
      undoFacts(undo({ shipping: 32000, xuReturned: true }), "buyer"),
    ).toEqual([
      "Trong đó có 32.000đ phí vận chuyển.",
      "7.106 xu đã được trả vào tài khoản xu của bạn.",
    ]);
    expect(
      undoFacts(undo({ shipping: 32000, sellerNet: -82396 }), "seller"),
    ).toEqual(["Trong đó có 32.000đ phí vận chuyển.", "Ví đã trừ 82.396đ."]);
  });

  it("names the fee against the total when the money is smaller", () => {
    const split = { money: 20000, xu: 62396, shipping: 32000 };
    const fee = "Trong tổng tiền hoàn 82.396đ có 32.000đ phí vận chuyển.";
    for (const over of [
      {
        ...split,
        stage: UndoStage.SELLER_OWES_CASH,
        channel: UndoChannel.SELLER_CASH,
      },
      { ...split, stage: UndoStage.MONEY_ON_THE_WAY },
    ]) {
      expect(undoFacts(undo(over), "buyer")).toEqual([
        fee,
        "62.396 xu sẽ về tài khoản xu của bạn.",
      ]);
      expect(undoFacts(undo(over), "seller")).toEqual([fee]);
    }
    expect(
      undoFacts(undo({ ...split, money: 32000, xu: 50396 }), "seller"),
    ).toEqual(["Trong đó có 32.000đ phí vận chuyển."]);
  });

  it("a return of nothing says why", () => {
    const vouchers = "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại.";
    const others =
      "Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền.";
    const nothing = (over: Partial<ViewUndo>) =>
      undo({
        returnKind: ReturnKind.GOODS,
        money: 0,
        xu: 0,
        asked: 0,
        ...over,
      });
    const pending = { undoId: "", stage: UndoStage.RETURN_WAITING_SELLER };
    const scheduled = { undoId: "", stage: UndoStage.REFUND_SCHEDULED };
    const cases = [
      [nothing(pending), vouchers],
      [nothing({}), vouchers],
      [nothing({ undoId: "", stage: UndoStage.RETURN_REJECTED }), ""],
      [nothing({ ...scheduled, asked: 82396 }), others],
      [nothing({ asked: 82396 }), ""],
      [nothing({ ...scheduled, partsUnknown: true }), ""],
    ] as const;
    for (const reader of READERS) {
      for (const [u, why] of cases) {
        const facts = undoFacts(u, reader);
        expect(facts.filter((f) => f === vouchers || f === others)).toEqual(
          why ? [why] : [],
        );
        const text = [
          undoSentence(u, reader, PaymentMethod.MOCK_MOMO),
          ...facts.filter((f) => !f.startsWith("Yêu cầu 82.396đ")),
        ].join(" ");
        expect(text).not.toMatch(/(^|[^\d.])0đ|\{|\}/);
      }
    }
    const say = (reader: UndoReader, over: Partial<ViewUndo>) =>
      undoSentence(nothing(over), reader, PaymentMethod.COD);
    expect(say("buyer", { ...scheduled, deadlineAt: "" })).toBe(
      "Yêu cầu đã được chấp nhận và được chốt.",
    );
    expect(say("buyer", {})).toBe("Yêu cầu đã được chấp nhận.");
    expect(say("seller", {})).toBe("Yêu cầu đã được chấp nhận. Đang ghi sổ.");
    expect(say("staff", {})).toBe("Đang chờ thanh toán ghi sổ.");
  });

  it("says what a claim without goods excludes", () => {
    const texts: Record<UndoReader, string> = {
      buyer:
        "Không gồm phí vận chuyển. Bạn không thể gửi thêm yêu cầu trả hàng cho đơn này.",
      seller:
        "Không gồm phí vận chuyển. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này.",
      staff:
        "Không gồm phí vận chuyển. Phí này chỉ được hoàn bằng hoàn tiền thiện chí. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này.",
    };
    const card = (over: Partial<ViewUndo>, reader: UndoReader) =>
      undoFacts(undo({ returnKind: ReturnKind.REFUND_ONLY, ...over }), reader);
    for (const reader of READERS) {
      const text = texts[reader];
      for (const over of [
        { undoId: "", stage: UndoStage.RETURN_WAITING_SELLER },
        { undoId: "", stage: UndoStage.REFUND_SCHEDULED },
        { stage: UndoStage.REFUND_BOOKING },
      ]) {
        expect(card(over, reader)).toContain(text);
      }
      for (const over of [
        { undoId: "", stage: UndoStage.RETURN_REJECTED },
        { undoId: "", stage: UndoStage.RETURN_CLOSED },
        { returnKind: ReturnKind.GOODS },
        { kind: UndoKind.GOODWILL, returnKind: ReturnKind.UNSPECIFIED },
      ]) {
        expect(card(over, reader).join(" ")).not.toContain("Không gồm phí");
      }
      expect(
        undoFacts(
          undo({ returnKind: ReturnKind.REFUND_ONLY }),
          reader,
          "en",
        ).join(" "),
      ).toContain("cannot request a further return for this order.");
    }
  });
});

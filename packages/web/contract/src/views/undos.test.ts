import { Timestamp } from "@bufbuild/protobuf";
import { proto3 } from "@bufbuild/protobuf";
import { afterEach, describe, expect, it } from "vitest";

import { NotificationCode } from "../generated/platform/notification/v1/notification_pb";
import {
  OrderUndo,
  ReturnReason,
  ReturnRejectReason,
  UndoAction,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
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
  mapUndo,
  undoBadge,
  undoFacts,
  undoSentence,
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
      }),
    );
    expect(view).toMatchObject({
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
});

import { OrderUndo } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  CancelReason,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";
import { components } from "@fe-platform/tokens";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { violations } from "../testing/axe";
import { UndoCard } from "./UndoCard";

const undo = (over: Partial<ViewUndo> = {}): ViewUndo => ({
  ...mapUndo(new OrderUndo()),
  key: "u1",
  undoId: "u1",
  returnId: "r1",
  kind: UndoKind.RETURN,
  stage: UndoStage.REFUND_BOOKING,
  channel: UndoChannel.PROVIDER,
  asked: 80000,
  money: 75290,
  xu: 7106,
  returnReason: ReturnReason.DAMAGED,
  returnNote: "Hộp bị móp",
  openedAt: "2026-11-02T17:00:00.000Z",
  ...over,
});

const card = (u: ViewUndo, reader: "buyer" | "seller" | "staff" = "buyer") => (
  <UndoCard undo={u} reader={reader} method={PaymentMethod.MOCK_MOMO}>
    <button type="button">Đã nhận tiền</button>
  </UndoCard>
);

const row = (label: string) =>
  screen.getByText(label, { selector: "dt" }).nextElementSibling?.textContent;

describe("UndoCard", () => {
  it("shows the kind, the stage, the sentence, the rows, the facts and the buttons", async () => {
    const { container } = render(card(undo()));
    expect(
      screen.getByRole("heading", { name: "Trả hàng" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Đã chấp nhận hoàn")).toBeInTheDocument();
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      "Đã chấp nhận hoàn 75.290đ và 7.106 xu.",
    );
    expect(row("Lý do")).toBe("sản phẩm bị hư hỏngHộp bị móp");
    expect(row("Yêu cầu")).toBe("80.000đ");
    expect(row("Hoàn")).toBe("75.290đ và 7.106 xu");
    expect(row("Gửi lúc")).toBe("00:00:00 3/11/2026");
    expect(
      screen.getByText("7.106 xu sẽ về tài khoản xu của bạn."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Đã nhận tiền" }),
    ).toBeInTheDocument();
    expect(await violations(container)).toEqual([]);
  });

  it("tones the badge of every stage", () => {
    const tone: Record<number, keyof typeof components.tone> = {
      [UndoStage.RETURN_WAITING_SELLER]: "warning",
      [UndoStage.REFUND_SCHEDULED]: "info",
      [UndoStage.RETURN_REJECTED]: "danger",
      [UndoStage.REFUND_BOOKING]: "info",
      [UndoStage.MONEY_ON_THE_WAY]: "info",
      [UndoStage.MONEY_STUCK]: "warning",
      [UndoStage.REFUND_REFUSED]: "info",
      [UndoStage.MONEY_PAID]: "success",
      [UndoStage.SELLER_OWES_CASH]: "warning",
      [UndoStage.SELLER_SAYS_PAID]: "info",
      [UndoStage.SELLER_OWES_RULED]: "warning",
      [UndoStage.UNDO_DONE]: "success",
      [UndoStage.IN_DISPUTE]: "warning",
    };
    const stages = Object.values(UndoStage).filter(
      (v): v is UndoStage => typeof v === "number",
    );
    for (const reader of ["buyer", "seller", "staff"] as const) {
      for (const stage of stages) {
        const { unmount } = render(card(undo({ stage }), reader));
        const want =
          reader === "staff" &&
          (stage === UndoStage.MONEY_STUCK ||
            stage === UndoStage.REFUND_REFUSED)
            ? "danger"
            : (tone[stage] ?? "neutral");
        expect(
          screen.getByTestId("undo-badge"),
          `${reader} ${UndoStage[stage]}`,
        ).toHaveClass(...components.tone[want].split(" "));
        unmount();
      }
    }
  });

  it("names an award that is not below what was asked", () => {
    render(
      card(undo({ asked: 397000, money: 400000, xu: 0, awarded: 400000 })),
    );
    expect(
      screen.getAllByText("Agora chấp nhận 400.000đ theo phán quyết."),
    ).toHaveLength(1);
    expect(screen.queryByText(/^Yêu cầu .*chấp nhận/)).not.toBeInTheDocument();
    expect(screen.queryByText(/không đủ/)).not.toBeInTheDocument();
  });

  it("says that an amount is an estimate or cannot be calculated", () => {
    const first = render(card(undo({ estimated: true })));
    expect(row("Hoàn")).toBe("75.290đ và 7.106 xu (dự kiến)");
    first.unmount();
    render(card(undo({ partsUnknown: true, money: 0, xu: 0, asked: 0 })));
    expect(row("Hoàn")).toBe("Chưa tính được");
    expect(screen.queryByText("Yêu cầu", { selector: "dt" })).toBeNull();
  });

  it("has no amount row when nothing goes back", () => {
    render(card(undo({ money: 0, xu: 0 })));
    expect(screen.queryByText("Hoàn", { selector: "dt" })).toBeNull();
  });

  it("names the reason of the cancel or of the return", () => {
    const first = render(
      card(
        undo({
          kind: UndoKind.CANCEL,
          cancelReason: CancelReason.PAYMENT_EXPIRED,
          returnNote: "",
        }),
        "seller",
      ),
    );
    expect(row("Lý do")).toContain("người mua không thanh toán đúng hạn");
    first.unmount();
    render(
      card(
        undo({
          stage: UndoStage.RETURN_REJECTED,
          rejectReason: ReturnRejectReason.GOODS_USED,
        }),
      ),
    );
    expect(row("Lý do")).toBe("sản phẩm bị hư hỏngHộp bị móp");
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      "Yêu cầu bị từ chối: hàng đã qua sử dụng.",
    );
  });

  it("lists the returned lines, with their value once decided", () => {
    const lines = [
      {
        orderItemId: "i1",
        title: "Áo thun",
        variantName: "Đỏ",
        quantity: 2,
        goodsValue: 120000,
        restock: null,
      },
      {
        orderItemId: "i2",
        title: "Quần",
        variantName: "",
        quantity: 1,
        goodsValue: 90000,
        restock: null,
      },
    ];
    const first = render(card(undo({ lines })));
    expect(row("Sản phẩm")).toBe("Áo thun (Đỏ) × 2: 120.000đQuần × 1: 90.000đ");
    first.unmount();
    const open = render(card(undo({ lines, undoId: "" })));
    expect(row("Sản phẩm")).toBe("Áo thun (Đỏ) × 2Quần × 1");
    open.unmount();
    render(card(undo()));
    expect(screen.queryByText("Sản phẩm", { selector: "dt" })).toBeNull();
  });

  it("titles a claim without goods and says what it excludes", () => {
    render(card(undo({ returnKind: ReturnKind.REFUND_ONLY }), "seller"));
    expect(
      screen.getByRole("heading", { name: "Hoàn tiền, không trả hàng" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Không gồm phí vận chuyển. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này.",
      ),
    ).toBeInTheDocument();
  });

  it("names the shipping fee", () => {
    const line = "Trong đó có 32.000đ phí vận chuyển.";
    for (const reader of ["buyer", "seller", "staff"] as const) {
      for (const over of [
        { estimated: true, undoId: "", asked: 429000, shipping: 32000 },
        { asked: 429000, shipping: 32000 },
        {
          stage: UndoStage.RETURN_REJECTED,
          asked: 429000,
          shipping: 32000,
        },
        { asked: 429000, shipping: 0 },
      ]) {
        const { unmount } = render(card(undo(over), reader));
        const shown =
          over.shipping > 0 && over.stage !== UndoStage.RETURN_REJECTED;
        expect(screen.queryByText(line) !== null).toBe(shown);
        unmount();
      }
    }
  });

  it("the badge follows the reader and the state has its time", () => {
    for (const [stage, buyer, staff] of [
      [UndoStage.REFUND_BOOKING, "Đã chấp nhận hoàn", "Chờ ghi sổ"],
      [UndoStage.MONEY_STUCK, "Chuyển tiền chậm", "Chuyển tiền thất bại"],
      [UndoStage.REFUND_REFUSED, "Đang kiểm tra", "Bị từ chối ghi sổ"],
      [UndoStage.MONEY_PAID, "Tiền đã về", "Tiền đã về"],
    ] as const) {
      for (const [reader, badge] of [
        ["buyer", buyer],
        ["staff", staff],
      ] as const) {
        const { unmount } = render(
          card(undo({ stage, stageAt: "2026-11-03T17:00:00.000Z" }), reader),
        );
        expect(screen.getByTestId("undo-badge")).toHaveTextContent(badge);
        expect(row("Trạng thái từ")).toBe("00:00:00 4/11/2026");
        unmount();
      }
    }
    render(card(undo({ stageAt: "" })));
    expect(screen.queryByText("Trạng thái từ", { selector: "dt" })).toBeNull();
  });
});

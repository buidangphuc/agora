import { setupUser } from "@/test/user";
import {
  ReturnKind,
  UndoAction,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type ViewUndo,
  undoBadge,
  undoFacts,
  undoSentence,
} from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor, within } from "@testing-library/react";
import type React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createDisputeAction } from "@/features/dispute/actions";
import type { ViewDispute } from "@/lib/gateway/disputes";

import { UndoSection } from "./UndoSection";
import { confirmCashReceivedAction } from "./actions";
import { makeUndo, makeUndoList } from "./domain/orderFixtures";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
vi.mock("./actions", () => ({
  createReturnRequestAction: vi.fn(),
  confirmCashReceivedAction: vi.fn(),
}));
vi.mock("./undoActions", () => ({
  quoteUndoAction: vi.fn(async () => ({ status: "unavailable" })),
}));
vi.mock("@/features/dispute/actions", () => ({ createDisputeAction: vi.fn() }));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const ESCALATE = { name: "Khiếu nại lên Agora" };
const MISSING = { name: "Chưa nhận được tiền" };
const RECEIVED = { name: "Đã nhận tiền" };
const CONFIRM = "Xác nhận đã nhận";
const REQUEST = { name: "Yêu cầu trả hàng" };
const METHOD = PaymentMethod.MOCK_MOMO;

const rejected = (over: Partial<ViewUndo> = {}) =>
  makeUndo({
    stage: UndoStage.RETURN_REJECTED,
    actions: [UndoAction.DISPUTE],
    ...over,
  });

const dispute = (over: Partial<ViewDispute> = {}): ViewDispute => ({
  id: "d1",
  orderId: "o1",
  claimantId: "b1",
  defendantId: "seller-1",
  reason: "Người bán từ chối vô lý",
  resolution: "",
  returnId: "r1",
  evidenceUrls: [],
  status: "OPEN",
  ruling: "",
  awardedValue: 0,
  awardLimit: 0,
  awardFixed: false,
  createdAt: "2026-10-22T00:00:00.000Z",
  ...over,
});

function section(
  undos: ViewUndo[],
  props: Partial<React.ComponentProps<typeof UndoSection>> = {},
) {
  return (
    <UndoSection
      orderId="o1"
      method={METHOD}
      list={makeUndoList(undos)}
      {...props}
    />
  );
}

const ALL_STAGES = Object.values(UndoStage).filter(
  (s): s is UndoStage => typeof s === "number",
);

beforeEach(() => vi.clearAllMocks());

describe("UndoSection", () => {
  it("draws every stage for the buyer", async () => {
    for (const method of [PaymentMethod.MOCK_MOMO, PaymentMethod.COD]) {
      for (const stage of [...ALL_STAGES, 99 as UndoStage]) {
        const undo = makeUndo({
          stage,
          undoId: "n1",
          asked: 90000,
          xu: 20000,
          channel:
            method === PaymentMethod.COD
              ? UndoChannel.SELLER_CASH
              : UndoChannel.NONE,
        });
        const { container, unmount } = render(section([undo], { method }));
        expect(screen.getByTestId("undo-badge")).toHaveTextContent(
          undoBadge(stage),
        );
        expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
          undoSentence(undo, "buyer", method),
        );
        const facts = undoFacts(undo, "buyer");
        expect(facts.length).toBeGreaterThan(0);
        for (const fact of facts) {
          expect(screen.getByTestId("undo-card")).toHaveTextContent(fact);
        }
        expect(screen.queryAllByRole("button")).toHaveLength(0);
        expect(await violations(container)).toEqual([]);
        unmount();
      }
    }
  });

  it("gives an unknown stage no button", () => {
    render(
      section([
        makeUndo({
          stage: 99 as UndoStage,
          actions: [UndoAction.CONFIRM_CASH, UndoAction.DISPUTE],
        }),
      ]),
    );
    expect(screen.queryAllByRole("button")).toHaveLength(0);
  });

  it("draws one button for each act of the buyer that is allowed", () => {
    render(
      section([
        makeUndo({
          stage: UndoStage.SELLER_SAYS_PAID,
          actions: [UndoAction.CONFIRM_CASH, UndoAction.DISPUTE],
        }),
      ]),
    );
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Đã nhận tiền",
      "Chưa nhận được tiền",
    ]);
    expect(screen.getByTestId("undo-action-confirm-cash")).toBeInTheDocument();
    expect(screen.getByTestId("undo-action-dispute")).toBeInTheDocument();
  });

  it("offers no refund control and no act of another reader", () => {
    render(
      section([
        makeUndo({
          actions: [
            UndoAction.APPROVE,
            UndoAction.REJECT,
            UndoAction.REFUND_NOW,
            UndoAction.CLOSE_CASH,
          ],
        }),
      ]),
    );
    expect(screen.queryAllByRole("button")).toHaveLength(0);
  });

  it("a claim without an amount names none", () => {
    render(
      section([
        makeUndo({ partsUnknown: true, money: 0, asked: 0 }),
        makeUndo({
          key: "u2",
          returnId: "r2",
          stage: UndoStage.SELLER_OWES_CASH,
          money: 18276,
        }),
      ]),
    );
    const [unknown, owed] = screen.getAllByTestId("undo-card");
    expect(unknown).toHaveTextContent("Chưa tính được số tiền hoàn.");
    expect(unknown).not.toHaveTextContent(/\d+đ/);
    expect(owed).toHaveTextContent("18.276đ");
  });

  it("shows the money and the xu of each refund", () => {
    render(
      section([
        makeUndo({ stage: UndoStage.MONEY_PAID, money: 30000, xu: 20000 }),
        makeUndo({
          key: "u2",
          returnId: "r2",
          stage: UndoStage.UNDO_DONE,
          money: 0,
          xu: 5000,
          asked: 0,
        }),
      ]),
    );
    const [both, xuOnly] = screen.getAllByTestId("undo-card");
    expect(both).toHaveTextContent("30.000đ và 20.000 xu");
    expect(xuOnly).toHaveTextContent("5.000 xu");
    expect(xuOnly).not.toHaveTextContent(/\dđ/);
  });

  it("says which xu came back", () => {
    const back = "20.000 xu đã được trả vào tài khoản xu của bạn.";
    const refund = (xuReturned: boolean) =>
      makeUndo({
        stage: UndoStage.SELLER_SAYS_PAID,
        money: 30000,
        xu: 20000,
        xuReturned,
      });
    const { rerender } = render(section([refund(true)]));
    expect(screen.getByText(back)).toBeInTheDocument();
    rerender(section([refund(false)]));
    expect(screen.queryByText(back)).toBeNull();
  });

  it("names a goodwill refund and offers only its cash steps", () => {
    render(
      section([
        makeUndo({
          kind: UndoKind.GOODWILL,
          stage: UndoStage.SELLER_OWES_CASH,
          channel: UndoChannel.SELLER_CASH,
          money: 18276,
          asked: 0,
          actions: [UndoAction.CONFIRM_CASH],
        }),
      ]),
    );
    expect(screen.getByText("Hoàn tiền thiện chí")).toBeInTheDocument();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Đã nhận tiền",
    ]);
  });

  it("shows what comes back", () => {
    const line = (id: string, variantName: string, goodsValue = 0) => ({
      orderItemId: id,
      title: "Áo thun",
      variantName,
      quantity: 1,
      goodsValue,
      restock: null,
    });
    render(
      section([
        makeUndo({
          returnKind: ReturnKind.GOODS,
          lines: [line("i1", "Đỏ"), line("i2", "Xanh")],
        }),
        makeUndo({
          key: "u2",
          undoId: "u2",
          returnId: "r2",
          stage: UndoStage.MONEY_PAID,
          returnKind: ReturnKind.GOODS,
          lines: [line("i3", "Vàng", 82396)],
        }),
        makeUndo({
          key: "r3",
          returnId: "r3",
          returnKind: ReturnKind.REFUND_ONLY,
        }),
        makeUndo({
          key: "u4",
          returnId: "r4",
          kind: UndoKind.GOODWILL,
          stage: UndoStage.SELLER_OWES_CASH,
          channel: UndoChannel.SELLER_CASH,
        }),
      ]),
    );
    const [open, decided, money, goodwill] = screen.getAllByTestId(
      "undo-card",
    ) as HTMLElement[];
    expect(open).toHaveTextContent("Áo thun (Đỏ) × 1");
    expect(open).toHaveTextContent("Áo thun (Xanh) × 1");
    expect(decided).toHaveTextContent("Áo thun (Vàng) × 1: 82.396đ");
    expect(money).toHaveTextContent("Hoàn tiền, không trả hàng");
    expect(money).not.toHaveTextContent("Sản phẩm");
    expect(goodwill).toHaveTextContent("Hoàn tiền thiện chí");
  });

  it("names the fee", () => {
    render(
      section([
        makeUndo({
          returnKind: ReturnKind.GOODS,
          money: 429000,
          asked: 429000,
          shipping: 32000,
        }),
      ]),
    );
    expect(screen.getByTestId("undo-card")).toHaveTextContent(
      "Trong đó có 32.000đ phí vận chuyển.",
    );
  });

  it("says what a claim without goods excludes", () => {
    render(
      section([
        makeUndo({
          returnKind: ReturnKind.REFUND_ONLY,
          money: 397000,
          asked: 397000,
        }),
      ]),
    );
    expect(screen.getByTestId("undo-card")).toHaveTextContent(
      "Không gồm phí vận chuyển. Bạn không thể gửi thêm yêu cầu trả hàng cho đơn này.",
    );
  });

  it("words the unpaid cash for a goodwill refund too", async () => {
    render(
      section([
        makeUndo({
          kind: UndoKind.GOODWILL,
          stage: UndoStage.SELLER_OWES_CASH,
          channel: UndoChannel.SELLER_CASH,
          asked: 0,
          actions: [UndoAction.DISPUTE],
        }),
      ]),
    );
    await setupUser().click(screen.getByRole("button", MISSING));
    const dialog = screen.getByRole("dialog", MISSING);
    expect(dialog).toHaveTextContent("chưa trả tiền");
    expect(dialog).not.toHaveTextContent("yêu cầu trả hàng");
  });

  it("dates an approved return and names owed cash", () => {
    render(
      section([
        makeUndo({
          stage: UndoStage.REFUND_SCHEDULED,
          deadlineAt: "2026-12-26T03:00:00.000Z",
        }),
        makeUndo({
          key: "u2",
          returnId: "r2",
          stage: UndoStage.SELLER_OWES_CASH,
          channel: UndoChannel.SELLER_CASH,
          money: 30000,
        }),
      ]),
    );
    const [approved, owed] = screen.getAllByTestId("undo-card");
    expect(approved).toHaveTextContent("26/12/2026");
    expect(approved).toHaveTextContent("10:00");
    expect(owed).toHaveTextContent("Chờ trả tiền mặt");
    expect(owed).toHaveTextContent("Người bán cần trả bạn 30.000đ tiền mặt.");
    expect(screen.queryByRole("button", { name: /Hoàn tiền/ })).toBeNull();
  });

  it("names the cash of a ruling", () => {
    render(
      section(
        [
          makeUndo({
            stage: UndoStage.SELLER_OWES_RULED,
            channel: UndoChannel.SELLER_CASH,
            money: 30000,
          }),
        ],
        {
          disputes: [dispute({ status: "RESOLVED", ruling: "BUYER_FAVOUR" })],
        },
      ),
    );
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      'Agora yêu cầu người bán trả bạn 30.000đ tiền mặt. Khi đã nhận đủ, hãy bấm "Đã nhận tiền".',
    );
  });

  it("offers to confirm the cash while it is open", async () => {
    vi.mocked(confirmCashReceivedAction).mockResolvedValue({ ok: true });
    const open = makeUndo({
      stage: UndoStage.SELLER_SAYS_PAID,
      money: 30000,
      actions: [UndoAction.CONFIRM_CASH],
    });
    const { rerender } = render(section([open]));
    const user = setupUser();
    await user.click(screen.getByRole("button", RECEIVED));
    expect(confirmCashReceivedAction).not.toHaveBeenCalled();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(
      "Chỉ xác nhận khi bạn đã nhận đủ 30.000đ.",
    );
    expect(await violations(document.body)).toEqual([]);
    await user.click(within(dialog).getByRole("button", { name: CONFIRM }));
    await waitFor(() =>
      expect(confirmCashReceivedAction).toHaveBeenCalledWith("o1", "r1"),
    );
    expect(toast.success).toHaveBeenCalled();
    rerender(section([makeUndo({ stage: UndoStage.UNDO_DONE, money: 30000 })]));
    expect(screen.queryByRole("button", RECEIVED)).toBeNull();
    expect(screen.getByTestId("undo-badge")).toHaveTextContent("Đã xong");
  });

  it("shows a refused cash confirmation", async () => {
    vi.mocked(confirmCashReceivedAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    render(
      section([
        makeUndo({
          stage: UndoStage.SELLER_OWES_CASH,
          actions: [UndoAction.CONFIRM_CASH],
        }),
      ]),
    );
    const user = setupUser();
    await user.click(screen.getByRole("button", RECEIVED));
    await user.click(screen.getByRole("button", { name: CONFIRM }));
    expect(
      await within(screen.getByRole("dialog")).findByRole("alert"),
    ).toHaveTextContent("refused");
  });

  it("says that there is nothing when the list was read and is empty", () => {
    render(section([]));
    expect(
      screen.getByText("Chưa có yêu cầu trả hàng hay hoàn tiền"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", REQUEST)).toBeNull();
  });

  it("leaves the offer of a return to the header of the page", () => {
    render(
      section([], {
        list: makeUndoList([rejected({ actions: [] })], {
          canRequestReturn: true,
        }),
      }),
    );
    expect(screen.queryByRole("button", REQUEST)).toBeNull();
  });

  it("claims nothing when the list was not read", async () => {
    const { container } = render(
      section([], { list: { status: "unavailable" } }),
    );
    expect(
      screen.getByText("Chưa tải được phần hoàn và trả."),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Thử lại",
    ]);
    expect(screen.queryByText(/Chưa có yêu cầu/)).toBeNull();
    expect(await violations(container)).toEqual([]);
  });

  describe("escalation to Agora", () => {
    it("shows the escalate button when DISPUTE is allowed", () => {
      render(section([rejected()]));
      expect(screen.getAllByRole("button", ESCALATE)).toHaveLength(1);
    });

    it("hides the escalate button when DISPUTE is not allowed", () => {
      render(section([rejected({ actions: [] })]));
      expect(screen.queryByRole("button", ESCALATE)).toBeNull();
    });

    it("follows the answer and not the list of disputes", () => {
      for (const props of [
        { disputes: [dispute({ status: "OPEN" })] },
        { disputes: [dispute({ status: "REJECTED" })] },
        { disputesFailed: true },
      ]) {
        const { unmount } = render(section([rejected()], props));
        expect(screen.getAllByRole("button", ESCALATE)).toHaveLength(1);
        unmount();
      }
      render(
        section([rejected({ actions: [] })], {
          disputes: [
            dispute({ id: "d2", status: "REJECTED" }),
            dispute({ id: "d3", status: "RESOLVED" }),
          ],
        }),
      );
      expect(screen.queryByRole("button", ESCALATE)).toBeNull();
    });

    it("keeps the form of a failed dispute open when the offer goes", async () => {
      vi.mocked(createDisputeAction).mockResolvedValue({
        ok: false,
        error: "refused",
      });
      const { rerender } = render(section([rejected()]));
      const user = setupUser();
      await user.click(screen.getByRole("button", ESCALATE));
      await user.selectOptions(
        screen.getByLabelText(/^Lý do khiếu nại/),
        "OTHER",
      );
      await user.type(screen.getByLabelText(/^Mô tả/), "Lý do");
      await user.click(screen.getByTestId("dispute-submit"));
      expect(await screen.findByText("refused")).toBeInTheDocument();
      rerender(section([rejected({ actions: [] })]));
      expect(screen.getByLabelText(/^Mô tả/)).toHaveValue("Lý do");
      await user.click(screen.getByTestId("dispute-submit"));
      await waitFor(() => expect(createDisputeAction).toHaveBeenCalledTimes(2));
      expect(screen.getByText("refused")).toBeInTheDocument();
    });

    it("keeps the steps of the cash during a dispute", () => {
      const inDispute = (over: Partial<ViewUndo>) =>
        makeUndo({
          stage: UndoStage.IN_DISPUTE,
          channel: UndoChannel.SELLER_CASH,
          money: 30000,
          actions: [UndoAction.CONFIRM_CASH],
          ...over,
        });
      render(
        section([
          inDispute({}),
          inDispute({ key: "u2", returnId: "r2", cashReported: true }),
        ]),
      );
      const [owed, reported] = screen.getAllByTestId("undo-card");
      for (const card of [owed, reported]) {
        expect(within(card).getByRole("button", RECEIVED)).toBeInTheDocument();
      }
      expect(screen.queryByTestId("undo-action-dispute")).toBeNull();
      expect(owed).not.toHaveTextContent("Người bán báo đã trả");
      expect(reported).toHaveTextContent("Người bán báo đã trả");
    });

    it("draws the whole card when the disputes were not read", async () => {
      const undo = makeUndo({
        stage: UndoStage.IN_DISPUTE,
        channel: UndoChannel.SELLER_CASH,
        money: 30000,
        actions: [UndoAction.CONFIRM_CASH],
      });
      const { container } = render(section([undo], { disputesFailed: true }));
      expect(screen.getByTestId("undo-badge")).toHaveTextContent(
        undoBadge(UndoStage.IN_DISPUTE),
      );
      expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
        undoSentence(undo, "buyer", METHOD),
      );
      expect(screen.getByRole("button", RECEIVED)).toBeInTheDocument();
      expect(
        screen.getByText("Không tải được danh sách khiếu nại."),
      ).toBeInTheDocument();
      expect(await violations(container)).toEqual([]);
    });

    it("names the claim of an escalable return", async () => {
      const user = setupUser();
      const { rerender } = render(section([rejected()]));
      await user.click(screen.getByRole("button", ESCALATE));
      expect(screen.getByRole("dialog", ESCALATE)).toHaveTextContent(
        "không đồng ý",
      );
      await user.keyboard("{Escape}");
      rerender(section([rejected({ stage: UndoStage.SELLER_OWES_CASH })]));
      await user.click(screen.getByRole("button", MISSING));
      const dialog = screen.getByRole("dialog", MISSING);
      expect(dialog).toHaveTextContent("chưa trả tiền");
      expect(dialog).not.toHaveTextContent("không đồng ý");
    });

    it("shows the list error of the disputes and still lists the cards", () => {
      render(section([rejected()], { disputesFailed: true }));
      expect(
        screen.getByText("Không tải được danh sách khiếu nại."),
      ).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Thử lại" })).toBeEnabled();
      expect(screen.getByTestId("undo-badge")).toHaveTextContent("Đã từ chối");
      expect(screen.getAllByRole("button", ESCALATE)).toHaveLength(1);
    });
  });

  describe("a dispute and its refund", () => {
    it("stands inside the card of its refund", () => {
      render(
        section([rejected()], {
          disputes: [dispute(), dispute({ id: "d2", returnId: "other" })],
        }),
      );
      const card = screen.getByTestId("undo-card");
      expect(within(card).getAllByTestId("dispute-item")).toHaveLength(1);
      const list = screen.getByRole("region", { name: "Khiếu nại" });
      expect(within(list).getAllByTestId("dispute-item")).toHaveLength(1);
      expect(card).not.toContainElement(list);
    });

    it("leaves no separate list when every dispute has its card", () => {
      render(section([rejected()], { disputes: [dispute()] }));
      expect(screen.queryByRole("region", { name: "Khiếu nại" })).toBeNull();
    });
  });
});

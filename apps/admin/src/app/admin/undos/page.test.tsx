import { cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { OrderUndo } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  UndoAction,
  UndoKind,
  UndoQueue,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapUndo } from "@fe-platform/contract/views/undos";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { violations } from "@fe-platform/ui/testing/axe";

import { getPrincipal } from "@/lib/gateway/session";
import { type UndoQueueCountRow, listUndoWork } from "@/lib/gateway/undos";

import UndosPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: () => "t",
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/undos", () => ({ listUndoWork: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const member = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });

const open = async (sp: Record<string, string> = {}) => {
  cleanup();
  const el = await UndosPage({ searchParams: Promise.resolve(sp) });
  return render(el as ReactElement);
};

const row = {
  undo: {
    ...mapUndo(new OrderUndo()),
    key: "u-1",
    undoId: "u-1",
    returnId: "r-1",
    orderId: "o-1",
    kind: UndoKind.RETURN,
    stage: UndoStage.SELLER_OWES_CASH,
    money: 30000,
    actions: [UndoAction.CLOSE_CASH],
  },
  since: new Date().toISOString(),
  late: false,
};

const answers = (counts: UndoQueueCountRow[]) =>
  vi.mocked(listUndoWork).mockImplementation(async (queue) => ({
    status: "ok",
    items: queue === UndoQueue.UNSPECIFIED ? [] : [row],
    nextCursor: "",
    counts,
  }));

const cashQueues = [
  { queue: UndoQueue.WAITING_SELLER, count: 0, oldestSince: "" },
  { queue: UndoQueue.SELLER_OWES, count: 2, oldestSince: "" },
];
const bookQueues = [{ queue: UndoQueue.NOT_BOOKED, count: 1, oldestSince: "" }];

beforeEach(() => {
  vi.clearAllMocks();
  member("return.view", "return.decide");
  answers(cashQueues);
});
afterEach(cleanup);

describe("the work page", () => {
  it("shows each right its part", async () => {
    const { container } = await open();
    expect(listUndoWork).toHaveBeenLastCalledWith(UndoQueue.SELLER_OWES, "");
    expect(
      screen.getByRole("link", { name: "Chờ trả tiền mặt (2)" }),
    ).toHaveAttribute("aria-current", "page");
    expect(screen.queryByRole("link", { name: /ghi sổ/ })).toBeNull();
    expect(
      screen.getByRole("button", { name: "Đóng khoản tiền mặt" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "o-1" })).toBeNull();
    expect(await violations(container)).toEqual([]);

    member("refund.view");
    answers(bookQueues);
    await open({ queue: "not_booked", cursor: "c-1" });
    expect(listUndoWork).toHaveBeenLastCalledWith(UndoQueue.NOT_BOOKED, "c-1");
    expect(screen.queryByRole("link", { name: /tiền mặt/ })).toBeNull();
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.getByRole("link", { name: "Trang đầu" })).toHaveAttribute(
      "href",
      "/admin/undos?queue=not_booked",
    );

    member("dispute.view", "dispute.decide");
    vi.mocked(listUndoWork).mockImplementation(async (queue) => ({
      status: "ok",
      items:
        queue === UndoQueue.UNSPECIFIED
          ? []
          : [
              {
                ...row,
                undo: {
                  ...row.undo,
                  stage: UndoStage.IN_DISPUTE,
                  disputeUnconfirmed: true,
                  actions: [UndoAction.CLOSE_DISPUTE_HOLD],
                },
              },
            ],
      nextCursor: "",
      counts: [{ queue: UndoQueue.IN_DISPUTE, count: 1, oldestSince: "" }],
    }));
    await open();
    expect(listUndoWork).toHaveBeenLastCalledWith(UndoQueue.IN_DISPUTE, "");
    expect(screen.queryByRole("link", { name: /tiền mặt/ })).toBeNull();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Đóng khoản giữ",
    ]);
    member("dispute.view");
    await open();
    expect(screen.queryAllByRole("button")).toEqual([]);

    vi.mocked(listUndoWork).mockClear();
    member("order.view");
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listUndoWork).not.toHaveBeenCalled();

    vi.mocked(getPrincipal).mockReturnValue(null);
    await open();
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/undos", {});
    expect(listUndoWork).not.toHaveBeenCalled();
    expect(metadata.referrer).toBe("no-referrer");
  });

  it("opens no queue of another right from the address", async () => {
    await open({ queue: "refused" });
    expect(listUndoWork).toHaveBeenLastCalledWith(UndoQueue.SELLER_OWES, "");
  });

  it("reads no rows without open work", async () => {
    answers([{ queue: UndoQueue.SELLER_OWES, count: 0, oldestSince: "" }]);
    await open();
    expect(screen.getByText("Không có việc nào đang chờ.")).toBeInTheDocument();
    expect(listUndoWork).toHaveBeenCalledTimes(1);
  });

  it("a failed queue claims nothing", async () => {
    vi.mocked(listUndoWork).mockImplementation(async (queue) =>
      queue === UndoQueue.UNSPECIFIED
        ? { status: "ok", items: [], nextCursor: "", counts: cashQueues }
        : { status: "unavailable" },
    );
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được danh sách này.",
    );
    expect(
      screen.getByRole("link", { name: "Chờ trả tiền mặt (2)" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Không có việc nào đang chờ.")).toBeNull();

    vi.mocked(listUndoWork).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được danh sách này.",
    );
    expect(screen.queryByText("Không có việc nào đang chờ.")).toBeNull();
  });
});

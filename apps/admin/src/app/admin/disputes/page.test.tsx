import { cleanup, render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resolveDisputeAction } from "@/features/dispute/actions";
import { getDispute, listDisputes } from "@/lib/gateway/disputes";
import type { ViewDispute } from "@/lib/gateway/disputes";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { listOrderUndos } from "@/lib/gateway/undos";
import {
  OrderUndo,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";
import DisputesPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/disputes", () => ({
  listDisputes: vi.fn(),
  getDispute: vi.fn(),
  resolveDispute: vi.fn(),
}));
vi.mock("@/lib/gateway/undos", () => ({ listOrderUndos: vi.fn() }));
vi.mock("@/features/dispute/actions", () => ({
  resolveDisputeAction: vi.fn(),
  createDisputeAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const admin = {
  id: "u-care",
  name: "Care",
  scopes: ["dispute.view", "dispute.decide"],
};
const viewer = { id: "u-view", name: "View", scopes: ["dispute.view"] };
const buyer = { id: "u-buyer", name: "Buyer", scopes: ["order.read"] };
const disputeRow: ViewDispute = {
  id: "d-1",
  orderId: "o-1",
  claimantId: "u-buyer",
  defendantId: "u-seller",
  reason: "Người bán từ chối vô lý",
  resolution: "",
  returnId: "r-1",
  evidenceUrls: [],
  status: "OPEN",
  ruling: "",
  awardedValue: 0,
  awardLimit: 0,
  awardFixed: false,
  createdAt: "2026-10-20T00:00:00.000Z",
};
const undo = (returnId: string, stage: UndoStage): ViewUndo => ({
  ...mapUndo(new OrderUndo()),
  key: returnId,
  returnId,
  orderId: "o-1",
  kind: UndoKind.RETURN,
  stage,
});
const CARD_FAILED = "Chưa tải được phần hoàn và trả.";
const open = async () =>
  render(
    await DisputesPage({ searchParams: Promise.resolve({ dispute: "d-1" }) }),
  );
const DISPUTES_UNAVAILABLE =
  "Không tải được danh sách khiếu nại. Vui lòng thử lại sau.";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(listDisputes).mockResolvedValue({
    status: "ok",
    disputes: [disputeRow],
    nextCursor: "",
  });
  vi.mocked(getDispute).mockResolvedValue({
    status: "ok",
    dispute: disputeRow,
  });
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listOrderUndos).mockResolvedValue({ status: "ok", undos: [] });
});

describe("/admin/disputes", () => {
  it("shows each part by its permission", async () => {
    vi.mocked(getPrincipal).mockReturnValue(viewer);
    render(await DisputesPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Người bán từ chối vô lý")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
    cleanup();

    vi.mocked(getPrincipal).mockReturnValue(admin);
    render(await DisputesPage({ searchParams: Promise.resolve({}) }));
    expect(
      screen.getByRole("button", { name: "Bắt đầu điều tra" }),
    ).toBeInTheDocument();
    cleanup();

    vi.clearAllMocks();
    vi.mocked(getToken).mockReturnValue("tok");
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u",
      name: "n",
      scopes: ["admin"],
    });
    render(
      await DisputesPage({
        searchParams: Promise.resolve({ dispute: "d-1" }),
      }),
    );
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listDisputes).not.toHaveBeenCalled();
    expect(getDispute).not.toHaveBeenCalled();
    expect(resolveDisputeAction).not.toHaveBeenCalled();
  });

  it("links the parties of the opened dispute to their customer page", async () => {
    vi.mocked(listDisputes).mockResolvedValue({
      status: "ok",
      disputes: [],
      nextCursor: "",
    });
    render(
      await DisputesPage({
        searchParams: Promise.resolve({ dispute: "d-1" }),
      }),
    );
    expect(screen.getByRole("link", { name: "u-buyer" })).toHaveAttribute(
      "href",
      "/admin/customers/u-buyer",
    );
    expect(screen.getByRole("link", { name: "u-seller" })).toHaveAttribute(
      "href",
      "/admin/customers/u-seller",
    );
  });

  it("redirects an anonymous visitor on the dispute page (Admin disputes: Anonymous visitor on the dispute tab is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await DisputesPage({ searchParams: Promise.resolve({}) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(vi.mocked(redirect).mock.calls[0][0]).toMatch(/^\/login/);
    expect(listDisputes).not.toHaveBeenCalled();
    expect(getDispute).not.toHaveBeenCalled();
  });

  it("renders 403 without dispute.view (Admin disputes: Non-admin sees the 403 result on the dispute tab)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    render(
      await DisputesPage({
        searchParams: Promise.resolve({ dispute: "d-1" }),
      }),
    );
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listDisputes).not.toHaveBeenCalled();
    expect(getDispute).not.toHaveBeenCalled();
    expect(screen.queryByText("Người bán từ chối vô lý")).toBeNull();
  });

  it("maps gateway PermissionDenied and Unauthenticated on the dispute page (Admin disputes: Gateway refusal and expired session)", async () => {
    vi.mocked(listDisputes).mockResolvedValueOnce({ status: "forbidden" });
    render(await DisputesPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(screen.queryByText("Người bán từ chối vô lý")).toBeNull();
    expect(redirect).not.toHaveBeenCalled();

    vi.mocked(listDisputes).mockResolvedValueOnce({
      status: "unauthenticated",
    });
    expect(
      await DisputesPage({ searchParams: Promise.resolve({}) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(vi.mocked(redirect).mock.calls[0][0]).toMatch(/^\/login/);
  });

  it("lists OPEN disputes by default (Admin disputes: Default list is OPEN, 20 per page)", async () => {
    render(await DisputesPage({ searchParams: Promise.resolve({}) }));
    expect(listDisputes).toHaveBeenCalledTimes(1);
    expect(vi.mocked(listDisputes).mock.calls[0][0]).toBe("OPEN");
    expect(vi.mocked(listDisputes).mock.calls[0][1] ?? "").toBe("");
    expect(screen.getByText("Người bán từ chối vô lý")).toBeInTheDocument();
  });

  it("forwards the status filter and cursor as the gateway status name (Admin disputes: Status filter and server order)", async () => {
    render(
      await DisputesPage({
        searchParams: Promise.resolve({
          status: "investigating",
          cursor: "c9",
        }),
      }),
    );
    expect(vi.mocked(listDisputes).mock.calls[0]).toEqual([
      "INVESTIGATING",
      "c9",
    ]);
  });

  it("falls back to OPEN on an unknown status (Admin disputes: Unknown status falls back to OPEN)", async () => {
    render(
      await DisputesPage({
        searchParams: Promise.resolve({ status: "bogus" }),
      }),
    );
    expect(vi.mocked(listDisputes).mock.calls[0][0]).toBe("OPEN");
  });

  it("shows the load failure without server text (Admin disputes: Load failure)", async () => {
    vi.mocked(listDisputes).mockResolvedValue({ status: "unavailable" });
    const { container } = render(
      await DisputesPage({ searchParams: Promise.resolve({}) }),
    );
    expect(screen.getByText(DISPUTES_UNAVAILABLE)).toBeInTheDocument();
    expect(screen.queryByText("Người bán từ chối vô lý")).toBeNull();
    expect(container.innerHTML).not.toMatch(/ConnectError|dial tcp/);
  });

  it("deep link renders the dispute detail (Admin disputes: Deep link opens one dispute)", async () => {
    vi.mocked(listDisputes).mockResolvedValue({
      status: "ok",
      disputes: [],
      nextCursor: "",
    });
    vi.mocked(getDispute).mockResolvedValue({
      status: "ok",
      dispute: {
        ...disputeRow,
        id: "d-7",
        status: "INVESTIGATING",
      },
    });
    render(
      await DisputesPage({
        searchParams: Promise.resolve({ dispute: "d-7" }),
      }),
    );
    expect(getDispute).toHaveBeenCalledTimes(1);
    expect(getDispute).toHaveBeenCalledWith("d-7");
    expect(screen.getByText("Người bán từ chối vô lý")).toBeInTheDocument();
    expect(screen.getAllByText("Đang điều tra").length).toBeGreaterThan(0);
    expect(
      screen.getByRole("button", { name: "Giải quyết" }),
    ).toBeInTheDocument();
  });

  it("deep link to an unknown dispute says so (Admin disputes: Deep link opens one dispute)", async () => {
    vi.mocked(getDispute).mockResolvedValue({ status: "not_found" });
    render(
      await DisputesPage({
        searchParams: Promise.resolve({ dispute: "d-404" }),
      }),
    );
    expect(getDispute).toHaveBeenCalledWith("d-404");
    expect(
      screen.getByText("Không tìm thấy khiếu nại này."),
    ).toBeInTheDocument();
  });

  it("shows the card of the disputed return above the form", async () => {
    vi.mocked(listDisputes).mockResolvedValue({
      status: "ok",
      disputes: [],
      nextCursor: "",
    });
    vi.mocked(listOrderUndos).mockResolvedValue({
      status: "ok",
      undos: [
        { ...undo("r-other", UndoStage.UNDO_DONE), returnNote: "Khoản khác" },
        { ...undo("r-1", UndoStage.IN_DISPUTE), returnNote: "Khoản này" },
      ],
    });
    const { container } = await open();
    expect(listOrderUndos).toHaveBeenCalledWith("o-1");
    const text = container.textContent ?? "";
    expect(text).toContain("Khoản này");
    expect(text).not.toContain("Khoản khác");
    expect(text.indexOf("Khoản này")).toBeLessThan(
      text.indexOf("Ghi chú xử lý"),
    );
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Bắt đầu điều tra",
      "Từ chối",
    ]);
    expect(await violations(document.body)).toEqual([]);
  });

  it("a failed read of the card keeps the form", async () => {
    vi.mocked(listOrderUndos).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByText(CARD_FAILED)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
    expect(
      screen.getAllByRole("button", { name: "Bắt đầu điều tra" }),
    ).toHaveLength(2);
  });

  it("offers only the end of a dispute whose refund is done", async () => {
    vi.mocked(listDisputes).mockResolvedValue({
      status: "ok",
      disputes: [],
      nextCursor: "",
    });
    vi.mocked(listOrderUndos).mockResolvedValue({
      status: "ok",
      undos: [undo("r-1", UndoStage.UNDO_DONE)],
    });
    await open();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Từ chối",
    ]);
  });
});

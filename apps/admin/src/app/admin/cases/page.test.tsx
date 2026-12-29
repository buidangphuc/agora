import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getDispute, listDisputes } from "@/lib/gateway/disputes";
import type { ViewDispute } from "@/lib/gateway/disputes";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import CasesPage from "./page";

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
vi.mock("@/features/dispute/actions", () => ({
  resolveDisputeAction: vi.fn(),
  createDisputeAction: vi.fn(),
}));
vi.mock("@/lib/gateway/referralRewards", () => ({
  listHeldRewards: vi.fn(async () => ({
    status: "ok",
    rows: [],
    nextCursor: "",
  })),
  resolveHeldReward: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

// Contract: default export `CasesPage({ searchParams: Promise<...> })` (async
// server component, Next 15) with the tabs disputes (default) and referral.

const admin = { id: "u-admin", name: "Admin", scopes: ["admin"] };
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
  statusText: "Đang chờ xử lý",
  ruling: "",
  rulingText: "",
  createdAt: "2026-10-20T00:00:00.000Z",
};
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
});

describe("CasesPage", () => {
  it("leads the old flags tab to its own page", async () => {
    render(
      await CasesPage({ searchParams: Promise.resolve({ tab: "reports" }) }),
    );
    expect(screen.queryByRole("link", { name: "Hoàn tiền COD" })).toBeNull();
    await CasesPage({ searchParams: Promise.resolve({ tab: "cod" }) });
    expect(redirect).toHaveBeenCalledWith("/admin/cod-flags");
  });

  it("redirects an anonymous visitor keeping the tab (Moderation UI: Anonymous visitor is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await CasesPage({ searchParams: Promise.resolve({ tab: "referral" }) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Fadmin%2Fcases");
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("renders 403 for a non-admin and calls no RPC (Moderation UI: Non-admin sees the 403 result)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    render(await CasesPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay lại trang chủ" }),
    ).toBeTruthy();
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("opens the disputes without a tab and draws one tab strip", async () => {
    render(await CasesPage({ searchParams: Promise.resolve({}) }));
    expect(listDisputes).toHaveBeenCalledWith("OPEN", "");
    expect(screen.getByRole("link", { name: "Khiếu nại" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(
      screen.getAllByRole("navigation", { name: "Hồ sơ cần xử lý" }),
    ).toHaveLength(1);
    expect(screen.queryByRole("link", { name: "Báo cáo" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Hàng chờ duyệt" })).toBeNull();
  });

  it("redirects an anonymous visitor on the disputes tab (Admin disputes: Anonymous visitor on the dispute tab is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await CasesPage({ searchParams: Promise.resolve({ tab: "disputes" }) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(vi.mocked(redirect).mock.calls[0][0]).toMatch(/^\/login/);
    expect(listDisputes).not.toHaveBeenCalled();
    expect(getDispute).not.toHaveBeenCalled();
  });

  it("renders 403 on the disputes tab for a non-admin (Admin disputes: Non-admin sees the 403 result on the dispute tab)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    render(
      await CasesPage({
        searchParams: Promise.resolve({ tab: "disputes", dispute: "d-1" }),
      }),
    );
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(listDisputes).not.toHaveBeenCalled();
    expect(getDispute).not.toHaveBeenCalled();
    expect(screen.queryByText("Người bán từ chối vô lý")).toBeNull();
  });

  it("maps gateway PermissionDenied and Unauthenticated on the disputes tab (Admin disputes: Gateway refusal and expired session)", async () => {
    vi.mocked(listDisputes).mockResolvedValueOnce({ status: "forbidden" });
    render(
      await CasesPage({ searchParams: Promise.resolve({ tab: "disputes" }) }),
    );
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(screen.queryByText("Người bán từ chối vô lý")).toBeNull();
    expect(redirect).not.toHaveBeenCalled();

    vi.mocked(listDisputes).mockResolvedValueOnce({
      status: "unauthenticated",
    });
    expect(
      await CasesPage({ searchParams: Promise.resolve({ tab: "disputes" }) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledTimes(1);
    expect(vi.mocked(redirect).mock.calls[0][0]).toMatch(/^\/login/);
  });

  it("lists OPEN disputes by default and marks the tab (Admin disputes: Default list is OPEN, 20 per page)", async () => {
    render(
      await CasesPage({ searchParams: Promise.resolve({ tab: "disputes" }) }),
    );
    expect(listDisputes).toHaveBeenCalledTimes(1);
    expect(vi.mocked(listDisputes).mock.calls[0][0]).toBe("OPEN");
    expect(vi.mocked(listDisputes).mock.calls[0][1] ?? "").toBe("");
    expect(screen.getByRole("link", { name: "Khiếu nại" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByText("Người bán từ chối vô lý")).toBeInTheDocument();
  });

  it("forwards the status filter and cursor as the gateway status name (Admin disputes: Status filter and server order)", async () => {
    render(
      await CasesPage({
        searchParams: Promise.resolve({
          tab: "disputes",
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
      await CasesPage({
        searchParams: Promise.resolve({ tab: "disputes", status: "bogus" }),
      }),
    );
    expect(vi.mocked(listDisputes).mock.calls[0][0]).toBe("OPEN");
  });

  it("shows the load failure without server text (Admin disputes: Load failure)", async () => {
    vi.mocked(listDisputes).mockResolvedValue({ status: "unavailable" });
    const { container } = render(
      await CasesPage({ searchParams: Promise.resolve({ tab: "disputes" }) }),
    );
    expect(screen.getByText(DISPUTES_UNAVAILABLE)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Khiếu nại" })).toBeInTheDocument();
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
        statusText: "Đang điều tra",
      },
    });
    render(
      await CasesPage({
        searchParams: Promise.resolve({ tab: "disputes", dispute: "d-7" }),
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
      await CasesPage({
        searchParams: Promise.resolve({ tab: "disputes", dispute: "d-404" }),
      }),
    );
    expect(getDispute).toHaveBeenCalledWith("d-404");
    expect(
      screen.getByText("Không tìm thấy khiếu nại này."),
    ).toBeInTheDocument();
  });
});

describe("the document tab that moved", () => {
  it("draws no document tab on any tab strip (KYC queue: The page stands alone)", async () => {
    for (const tab of ["referral", "disputes"]) {
      const view = render(
        await CasesPage({ searchParams: Promise.resolve({ tab }) }),
      );
      expect(
        screen.queryByRole("link", { name: "Xác minh người bán" }),
      ).toBeNull();
      view.unmount();
    }
  });
});

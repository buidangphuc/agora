import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listReports } from "@/lib/gateway/reports";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import ReportsPage from "./page";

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
vi.mock("@/lib/gateway/moderation", () => ({
  listModerationQueue: vi.fn(),
  moderateListing: vi.fn(),
}));
vi.mock("@/lib/gateway/reports", () => ({
  listReports: vi.fn(),
  resolveReport: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const UNAVAILABLE = "Không tải được danh sách báo cáo. Vui lòng thử lại sau.";
const DENIED = "Tài khoản của bạn không có quyền xem trang này.";

const report = {
  id: "r-1",
  listingId: "l-77",
  reason: ModerationReason.SCAM,
  note: "Nghi lừa đảo",
  reporterId: "u-rep",
  status: "open",
  createdAt: "2026-10-05T17:00:00.000Z",
  resolutionNote: "",
};

const member = (...scopes: string[]) => ({ id: "u", name: "M", scopes });

const open = async (sp: Record<string, string> = {}) =>
  render(await ReportsPage({ searchParams: Promise.resolve(sp) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(member("report.view"));
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listReports).mockResolvedValue({
    status: "ok",
    items: [report],
    nextCursor: "",
  } as never);
});

describe("ReportsPage", () => {
  it("defaults to the reports tab with OPEN (Moderation UI: Default tab is reports with status OPEN)", async () => {
    await open();
    expect(listReports).toHaveBeenCalledTimes(1);
    expect(listReports).toHaveBeenCalledWith("open", "");
    expect(screen.getByText("Nghi lừa đảo")).toBeInTheDocument();
  });

  it("forwards status and cursor to the reports call", async () => {
    await open({ status: "ACTIONED", cursor: "c9" });
    expect(listReports).toHaveBeenCalledWith("actioned", "c9");
  });

  it("falls back on unknown tab and status (Moderation UI: Unknown tab or status falls back)", async () => {
    await open({ tab: "evil", status: "bogus" });
    expect(listReports).toHaveBeenCalledWith("open", "");
  });

  it("draws the controls of the permissions held", async () => {
    const view = await open();
    for (const name of ["Xử lý tin đăng", "Đóng báo cáo"])
      expect(screen.queryByRole("button", { name })).toBeNull();
    expect(screen.queryByRole("link", { name: "Xem đánh giá" })).toBeNull();
    view.unmount();
    vi.mocked(getPrincipal).mockReturnValue(
      member(
        "report.view",
        "report.decide",
        "moderation.decide",
        "review.view",
      ),
    );
    await open();
    for (const name of ["Xử lý tin đăng", "Đóng báo cáo"])
      expect(screen.getByRole("button", { name })).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Xem đánh giá" }),
    ).toBeInTheDocument();
  });

  it("sends a guest to the login with the filter", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open({ status: "DISMISSED" });
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Freports%3Fstatus%3DDISMISSED",
    );
    expect(listReports).not.toHaveBeenCalled();
  });

  it("refuses a member without report.view before a call", async () => {
    vi.mocked(getPrincipal).mockReturnValue(member("admin", "moderation.view"));
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listReports).not.toHaveBeenCalled();
  });

  it("shows the refusal of the gateway", async () => {
    vi.mocked(listReports).mockResolvedValue({ status: "forbidden" } as never);
    await open();
    expect(screen.getByText(DENIED)).toBeInTheDocument();
  });

  it("sends an expired session to the login", async () => {
    vi.mocked(listReports).mockResolvedValue({
      status: "unauthenticated",
    } as never);
    await open();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Freports",
    );
  });

  it("shows the reports unavailable state and keeps the tabs (Moderation UI: Reports backend unavailable)", async () => {
    vi.mocked(listReports).mockResolvedValue({
      status: "unavailable",
    } as never);
    const { container } = await open();
    expect(screen.getByText(UNAVAILABLE)).toBeInTheDocument();
    expect(container.innerHTML).not.toMatch(/ConnectError|dial tcp/);
  });
});

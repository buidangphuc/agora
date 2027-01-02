import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { CodFlagRow } from "@/lib/gateway/codFlags";

import { CodFlagsView } from "./CodFlagsView";
import { resolveCodFlagAction } from "./codFlagActions";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("./codFlagActions", () => ({ resolveCodFlagAction: vi.fn() }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const row = (over: Partial<CodFlagRow> = {}): CodFlagRow => ({
  id: "f1",
  sellerId: "seller-1",
  settled: 5,
  delivered: 24,
  windowStart: "2026-11-25T00:00:00.000Z",
  createdAt: "2026-12-25T00:00:00.000Z",
  outcome: "",
  note: "",
  returns: [
    {
      id: "r1",
      orderId: "o-77",
      amount: 120000,
      settledAt: "2026-12-24T17:30:00.000Z",
    },
  ],
  ...over,
});

const show = (rows: CodFlagRow[], extra = {}) =>
  render(
    <CodFlagsView
      rows={rows}
      nextCursor=""
      status="OPEN"
      canDecide
      linkSeller
      {...extra}
    />,
  );

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

describe("CodFlagsView", () => {
  it("shows the counts, the share, the returns and the link to the seller", () => {
    show([row()]);
    const [, first] = screen.getAllByRole("row");
    for (const text of ["5 / 24", "21%", "o-77", "120.000đ"]) {
      expect(first).toHaveTextContent(text);
    }
    expect(first).toHaveTextContent("2026-12-25 00:30");
    expect(
      within(first as HTMLElement).getByRole("link", { name: "seller-1" }),
    ).toHaveAttribute("href", "/admin/users?query=seller-1");
  });

  it("filters by status and links the next page", () => {
    show([row()], { nextCursor: "c 1" });
    const filter = screen.getByRole("navigation", {
      name: "Lọc cảnh báo hoàn tiền COD",
    });
    const links = within(filter).getAllByRole("link");
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "/admin/cod-flags?status=open",
      "/admin/cod-flags?status=resolved",
    ]);
    expect(links[0]).toHaveAttribute("aria-current", "true");
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/cod-flags?status=open&cursor=c+1&page=2",
    );
  });

  it("shows the decision of a closed flag and offers no action", () => {
    show([row({ outcome: "ACTIONED", note: "Đã khóa shop" })], {
      status: "RESOLVED",
    });
    const [, first] = screen.getAllByRole("row");
    expect(first).toHaveTextContent("Đã xử lý");
    expect(first).toHaveTextContent("Đã khóa shop");
    expect(screen.queryAllByRole("button")).toEqual([]);
  });

  it("offers no decision and no user link without the permissions", () => {
    show([row()], { canDecide: false, linkSeller: false });
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.queryByRole("link", { name: "seller-1" })).toBeNull();
  });

  it("says that there is no flag", () => {
    show([]);
    expect(screen.getByText("Không có cảnh báo nào.")).toBeInTheDocument();
  });

  it("asks for a note before it sends a decision", async () => {
    vi.mocked(resolveCodFlagAction).mockResolvedValue({
      ok: true,
      message: "Đã bỏ qua cảnh báo.",
    });
    show([row()]);
    press("Bỏ qua");
    expect(screen.getByRole("button", { name: "Xác nhận" })).toBeDisabled();
    expect(resolveCodFlagAction).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/Ghi chú/), {
      target: { value: "Hàng tươi sống" },
    });
    press("Xác nhận");
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã bỏ qua cảnh báo."),
    );
    expect(resolveCodFlagAction).toHaveBeenCalledTimes(1);
    expect(resolveCodFlagAction).toHaveBeenCalledWith(
      "f1",
      "DISMISSED",
      "Hàng tươi sống",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the dialog and the note when the decision fails", async () => {
    vi.mocked(resolveCodFlagAction).mockResolvedValue({
      ok: false,
      error: "Đang gián đoạn",
    });
    show([row()]);
    press("Đã xử lý");
    fireEvent.change(screen.getByLabelText(/Ghi chú/), {
      target: { value: "Đã khóa shop" },
    });
    press("Xác nhận");
    expect(await screen.findByText("Đang gián đoạn")).toBeInTheDocument();
    expect(resolveCodFlagAction).toHaveBeenCalledWith(
      "f1",
      "ACTIONED",
      "Đã khóa shop",
    );
    expect(screen.getByLabelText(/Ghi chú/)).toHaveValue("Đã khóa shop");
  });

  it("has no axe violations with an open dialog", async () => {
    const { baseElement } = show([row()]);
    press("Bỏ qua");
    expect(await violations(baseElement)).toEqual([]);
  });
});

import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal, getToken } from "@/lib/gateway/session";
import { listPlatformVouchers } from "@/lib/gateway/vouchers";
import { getXuLiability } from "@/lib/gateway/xu";

import VouchersPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/vouchers", () => ({ listPlatformVouchers: vi.fn() }));
vi.mock("@/lib/gateway/xu", () => ({ getXuLiability: vi.fn() }));

const admin = {
  id: "u-admin",
  name: "Admin",
  scopes: ["admin", "promotion.admin", "voucher.view", "voucher.edit"],
};

const voucher = {
  id: "v-1",
  code: "SALE11",
  scope: "platform" as const,
  sellerId: "",
  discountType: "fixed" as const,
  discountValue: 20000,
  minSpend: 0,
  maxDiscount: 0,
  quota: 0,
  used: 4,
  active: true,
  startsAt: "2020-01-01T00:00:00.000Z",
  endsAt: "2099-01-01T00:00:00.000Z",
};

const page = (sp: Record<string, string> = {}) =>
  VouchersPage({ searchParams: Promise.resolve(sp) });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listPlatformVouchers).mockResolvedValue({
    status: "ok",
    vouchers: [voucher],
    nextCursor: "c2",
  });
  vi.mocked(getXuLiability).mockResolvedValue({
    open: 1204520,
    expiring: 300,
    earned: [
      { source: "CHECK_IN", amount: 200 },
      { source: "REFERRAL", amount: 40000 },
    ],
    held: 1500,
    spent: 98000,
    returned: 7600,
    expired: 540,
  });
});

describe("VouchersPage", () => {
  it("lists platform vouchers with their real state and links", async () => {
    render(await page({ cursor: "c1" }));
    expect(listPlatformVouchers).toHaveBeenCalledWith("c1");
    const rows = screen.getAllByTestId("voucher-row");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("Đang chạy");
    expect(rows[0]).toHaveTextContent("4 / không giới hạn");
    expect(screen.getByRole("link", { name: "SALE11" })).toHaveAttribute(
      "href",
      "/admin/vouchers/SALE11",
    );
    expect(
      screen.getByRole("link", { name: "Tạo voucher sàn" }),
    ).toHaveAttribute("href", "/admin/vouchers/new");
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/vouchers?cursor=c2",
    );
    expect(metadata.referrer).toBe("no-referrer");
  });

  it("V28 shows a stopped voucher as stopped in the list", async () => {
    vi.mocked(listPlatformVouchers).mockResolvedValue({
      status: "ok",
      vouchers: [{ ...voucher, active: false }],
      nextCursor: "",
    });
    render(await page());
    expect(screen.getByTestId("voucher-row")).toHaveTextContent("Đã ngừng");
    expect(screen.queryByText("Đang chạy")).toBeNull();
  });

  it("V32 a non-admin sees the forbidden screen with no Stop or Edit control", async () => {
    vi.mocked(getPrincipal).mockReturnValue({ ...admin, scopes: [] });
    render(await page());
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Ngừng/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Sửa/ })).toBeNull();
    expect(screen.queryAllByTestId("voucher-row")).toHaveLength(0);
  });

  it("V32 a non-admin sees the forbidden screen with no Stop or Edit control (admin token without promotion.admin)", async () => {
    vi.mocked(getPrincipal).mockReturnValue({ ...admin, scopes: ["admin"] });
    render(await page());
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Ngừng/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Sửa/ })).toBeNull();
    expect(screen.queryAllByTestId("voucher-row")).toHaveLength(0);
  });

  it("shows the empty state", async () => {
    vi.mocked(listPlatformVouchers).mockResolvedValue({
      status: "ok",
      vouchers: [],
      nextCursor: "",
    });
    render(await page());
    expect(screen.getByText("Chưa có voucher sàn nào")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("shows an alert when the promotion service is unavailable", async () => {
    vi.mocked(listPlatformVouchers).mockResolvedValue({
      status: "unavailable",
    });
    render(await page());
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách voucher",
    );
  });

  it("redirects a guest to login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(await page()).toBeNull();
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/vouchers")}`,
    );
    expect(listPlatformVouchers).not.toHaveBeenCalled();
  });

  it("shows 403 without the admin scope or when the gateway denies", async () => {
    vi.mocked(getPrincipal).mockReturnValue({ ...admin, scopes: [] });
    render(await page());
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(listPlatformVouchers).not.toHaveBeenCalled();

    vi.mocked(getPrincipal).mockReturnValue(admin);
    vi.mocked(listPlatformVouchers).mockResolvedValue({ status: "forbidden" });
    render(await page());
    expect(
      screen.getByText("Gateway từ chối quyền admin cho phiên đăng nhập này."),
    ).toBeInTheDocument();
  });
});

describe("VouchersPage xu card", () => {
  it("shows open xu, xu that expire soon and xu earned by source", async () => {
    render(await page());
    const card = screen.getByTestId("xu-liability");
    for (const text of [
      "1.204.520 xu",
      "300 xu",
      "Điểm danh",
      "200 xu",
      "Giới thiệu bạn bè",
      "40.000 xu",
    ]) {
      expect(card).toHaveTextContent(text);
    }
  });

  it("shows the xu held, spent, returned and expired", async () => {
    render(await page());
    const card = screen.getByTestId("xu-liability");
    for (const text of [
      "Đang giữ cho đơn chưa đặt xong1.500 xu",
      "Đã dùng trong 30 ngày qua98.000 xu",
      "Đã hoàn trong 30 ngày qua7.600 xu",
      "Đã hết hạn trong 30 ngày qua540 xu",
    ]) {
      expect(card).toHaveTextContent(text);
    }
  });

  it("says that the xu could not be read and shows no zero", async () => {
    vi.mocked(getXuLiability).mockResolvedValue(null);
    render(await page());
    const card = screen.getByTestId("xu-liability");
    expect(card).toHaveTextContent("Chưa tải được số xu");
    expect(card).not.toHaveTextContent("0 xu");
  });
});

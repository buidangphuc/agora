import { render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import VoucherDetailPage from "@/app/admin/vouchers/[code]/page";
import VouchersPage from "@/app/admin/vouchers/page";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { getVoucher, listPlatformVouchers } from "@/lib/gateway/vouchers";
import { getXuLiability } from "@/lib/gateway/xu";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/headers", () => ({ headers: vi.fn(), cookies: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/vouchers", () => ({
  getVoucher: vi.fn(),
  listPlatformVouchers: vi.fn(),
}));
vi.mock("@/lib/gateway/xu", () => ({ getXuLiability: vi.fn() }));
vi.mock("./actions", () => ({
  createPlatformVoucherAction: vi.fn(),
  deactivateVoucherAction: vi.fn(),
  deleteVoucherAction: vi.fn(),
  updateVoucherAction: vi.fn(),
}));

const voucher = {
  id: "v-1",
  code: "SALE11",
  scope: "platform" as const,
  sellerId: "",
  discountType: "percent" as const,
  discountValue: 10,
  minSpend: 0,
  maxDiscount: 0,
  quota: 100,
  used: 0,
  active: true,
  startsAt: "2098-12-31T17:00:00.000Z",
  endsAt: "2099-01-31T17:00:00.000Z",
};

function as(...scopes: string[]) {
  vi.mocked(getPrincipal).mockReturnValue({ id: "s", name: "s", scopes });
}

const list = async () =>
  render(
    (await VouchersPage({
      searchParams: Promise.resolve({}),
    })) as ReactElement,
  );

const detail = async () =>
  render(
    (await VoucherDetailPage({
      params: Promise.resolve({ code: "SALE11" }),
    })) as ReactElement,
  );

const CONTROL = /Tạo voucher|Ngừng|Xoá|Xóa|Lưu|Sửa/;

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listPlatformVouchers).mockResolvedValue({
    status: "ok",
    vouchers: [voucher],
    nextCursor: "",
  });
  vi.mocked(getVoucher).mockResolvedValue({ status: "ok", voucher });
  vi.mocked(getXuLiability).mockResolvedValue({
    status: "unavailable",
  } as never);
});

describe("voucher pages with voucher.view only", () => {
  it("a viewer sees no control", async () => {
    as("voucher.view");
    const first = await list();
    expect(screen.getByText("SALE11")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("link", { name: CONTROL })).toBeNull();
    first.unmount();
    await detail();
    expect(screen.getByTestId("voucher-details")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("the xu card is for the owner", async () => {
    as("voucher.view", "voucher.edit");
    const first = await list();
    expect(getXuLiability).not.toHaveBeenCalled();
    expect(screen.queryByText(/xu/i)).toBeNull();
    expect(screen.getByRole("link", { name: "Tạo voucher sàn" })).toBeVisible();
    first.unmount();
    as("voucher.view", "voucher.edit", "admin", "promotion.admin");
    await list();
    expect(getXuLiability).toHaveBeenCalledTimes(1);
  });
});

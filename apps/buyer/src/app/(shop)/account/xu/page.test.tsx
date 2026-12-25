import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import { getMyXu, listMyXuEntries } from "@/lib/gateway/xu";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  }),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/xu", () => ({
  getMyXu: vi.fn(),
  listMyXuEntries: vi.fn(),
}));
vi.mock("@/features/welcome/WelcomePanel", () => ({
  WelcomePanel: () => null,
}));

import XuPage from "./page";

const page = (sp: Record<string, string> = {}) =>
  XuPage({ searchParams: Promise.resolve(sp) });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u", name: "t", scopes: [] });
  vi.mocked(getMyXu).mockResolvedValue({
    balance: 10200,
    streak: 4,
    nextExpiryXu: 200,
    nextExpiryDate: "25/12/2027",
  });
  vi.mocked(listMyXuEntries).mockResolvedValue({
    entries: [
      {
        id: "3",
        kind: "EXPIRE",
        amount: -200,
        createdAt: "3/12/2026",
        orderId: "",
      },
      {
        id: "2",
        kind: "REFERRAL",
        amount: 10000,
        createdAt: "2/12/2026",
        orderId: "",
      },
      {
        id: "1",
        kind: "CHECK_IN",
        amount: 200,
        createdAt: "1/12/2026",
        orderId: "",
      },
    ],
    nextCursor: "",
  });
});

describe("/account/xu", () => {
  it("sends a guest to the login page", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(page()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Faccount%2Fxu");
  });

  it("shows balance, streak and the next expiry", async () => {
    const { container } = render(await page());
    expect(screen.getByText("10.200 xu")).toBeInTheDocument();
    expect(screen.getByText("4 ngày")).toBeInTheDocument();
    expect(
      screen.getByText("200 xu hết hạn ngày 25/12/2027"),
    ).toBeInTheDocument();
    expect(await violations(container)).toEqual([]);
  });

  it("shows the history in plain words", async () => {
    render(await page());
    for (const text of [
      "Điểm danh hằng ngày",
      "Thưởng giới thiệu bạn bè",
      "Xu hết hạn",
      "+200 xu",
      "+10.000 xu",
      "-200 xu",
    ]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
  });

  it("names spent and returned xu", async () => {
    vi.mocked(listMyXuEntries).mockResolvedValue({
      entries: [
        {
          id: "2",
          kind: "RETURN",
          amount: 50,
          createdAt: "2/12/2026",
          orderId: "",
        },
        {
          id: "1",
          kind: "SPEND",
          amount: -50,
          createdAt: "1/12/2026",
          orderId: "",
        },
      ],
      nextCursor: "",
    });
    render(await page());
    expect(screen.getByText("Dùng xu cho đơn hàng")).toBeInTheDocument();
    expect(screen.getByText("Hoàn xu")).toBeInTheDocument();
  });

  it("links spent and returned xu to the order and gives the rules", async () => {
    vi.mocked(listMyXuEntries).mockResolvedValue({
      entries: [
        {
          id: "3",
          kind: "EXPIRE",
          amount: -20,
          createdAt: "3/12/2026",
          orderId: "",
        },
        {
          id: "2",
          kind: "RETURN",
          amount: 50,
          createdAt: "2/12/2026",
          orderId: "order-aaaa-1111",
        },
        {
          id: "1",
          kind: "SPEND",
          amount: -50,
          createdAt: "1/12/2026",
          orderId: "order-aaaa-1111",
        },
      ],
      nextCursor: "",
    });
    render(await page());
    const links = screen.getAllByRole("link", { name: "Đơn #order-aa" });
    expect(links).toHaveLength(2);
    for (const link of links) {
      expect(link).toHaveAttribute("href", "/account/orders/order-aaaa-1111");
    }
    const rules = screen.getByRole("list", { name: "Cách dùng xu" });
    expect(rules.children).toHaveLength(5);
    for (const rule of [
      "Điểm danh",
      "1 xu = 1đ",
      "12 tháng",
      "hủy",
      "tiền mặt",
    ]) {
      expect(rules).toHaveTextContent(rule);
    }
  });

  it("pages through the history", async () => {
    vi.mocked(listMyXuEntries).mockResolvedValue({
      entries: [],
      nextCursor: "a b",
    });
    render(await page({ cursor: "c1" }));
    expect(listMyXuEntries).toHaveBeenCalledWith("c1");
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/account/xu?cursor=a%20b",
    );
    expect(screen.getByRole("link", { name: "Trang đầu" })).toHaveAttribute(
      "href",
      "/account/xu",
    );
  });

  it("says that the xu could not be read and shows no zero", async () => {
    vi.mocked(getMyXu).mockRejectedValue(new Error("down"));
    vi.mocked(listMyXuEntries).mockRejectedValue(new Error("down"));
    render(await page());
    expect(screen.getByText("Chưa tải được số xu.")).toBeInTheDocument();
    expect(screen.getByText("Chưa tải được lịch sử xu.")).toBeInTheDocument();
    expect(screen.queryByText(/0 xu/)).toBeNull();
    expect(screen.queryByText("Chưa có giao dịch xu nào.")).toBeNull();
  });
});

import { cleanup, render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal, getToken } from "@/lib/gateway/session";
import { getXuLiability } from "@/lib/gateway/xu";

import XuPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/xu", () => ({ getXuLiability: vi.fn() }));

const open = async () => render((await XuPage()) as ReactElement);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["xu.view"],
  });
  vi.mocked(getToken).mockReturnValue("tok");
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
afterEach(cleanup);

describe("XuPage", () => {
  it("shows the numbers or a message", async () => {
    await open();
    const card = screen.getByTestId("xu-liability");
    for (const text of [
      "1.204.520 xu",
      "300 xu",
      "Điểm danh",
      "200 xu",
      "Thưởng giới thiệu bạn bè",
      "40.000 xu",
      "Đang giữ cho đơn chưa đặt xong1.500 xu",
      "Đã dùng trong 30 ngày qua98.000 xu",
      "Đã hoàn trong 30 ngày qua7.600 xu",
      "Đã hết hạn trong 30 ngày qua540 xu",
    ]) {
      expect(card).toHaveTextContent(text);
    }
    cleanup();
    vi.mocked(getXuLiability).mockResolvedValue(null);
    await open();
    const failed = screen.getByTestId("xu-liability");
    expect(failed).toHaveTextContent("Chưa tải được số xu");
    expect(failed).not.toHaveTextContent("0 xu");
    expect(metadata.referrer).toBe("no-referrer");
  });

  it("calls nothing without xu.view or a session", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u",
      name: "u",
      scopes: ["admin"],
    });
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open();
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Fadmin%2Fxu");
    expect(getXuLiability).not.toHaveBeenCalled();
  });
});

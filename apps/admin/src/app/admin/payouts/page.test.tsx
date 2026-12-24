import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listPayouts } from "@/lib/gateway/payouts";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import PayoutsPage from "./page";

vi.mock("next/navigation", () => ({ redirect: vi.fn(), notFound: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/payouts", () => ({
  listPayouts: vi.fn(),
  resolvePayout: vi.fn(),
}));

const open = async (sp = {}) =>
  render(await PayoutsPage({ searchParams: Promise.resolve(sp) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "a1",
    name: "root",
    scopes: ["admin"],
  });
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listPayouts).mockResolvedValue({
    status: "ok",
    rows: [],
    nextCursor: "",
  });
});

describe("PayoutsPage", () => {
  it("lists the pending payouts by default", async () => {
    await open();
    expect(listPayouts).toHaveBeenCalledTimes(1);
    expect(listPayouts).toHaveBeenCalledWith("PENDING", "");
    expect(
      screen.getByRole("heading", { name: "Yêu cầu rút tiền" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Không có yêu cầu rút tiền nào."),
    ).toBeInTheDocument();
  });

  it("forwards the status and the cursor", async () => {
    await open({ status: "rejected", cursor: "c1" });
    expect(listPayouts).toHaveBeenCalledWith("REJECTED", "c1");
  });

  it("does not list payouts without the admin scope", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    await open();
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(listPayouts).not.toHaveBeenCalled();
  });

  it("sends a guest and an expired session to the login", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "unauthenticated" });
    await open();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Fpayouts",
    );
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open();
    expect(redirect).toHaveBeenCalledTimes(2);
    expect(listPayouts).toHaveBeenCalledTimes(1);
  });

  it("shows the refusal of the gateway", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "forbidden" });
    await open();
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
  });

  it("shows an error instead of an empty list when the list fails", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách yêu cầu rút tiền. Vui lòng thử lại sau.",
    );
    expect(screen.queryByText("Không có yêu cầu rút tiền nào.")).toBeNull();
  });
});

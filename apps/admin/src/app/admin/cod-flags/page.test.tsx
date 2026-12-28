import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { listCodFlags } from "@/lib/gateway/codFlags";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import CodFlagsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: () => "t",
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/codFlags", () => ({
  listCodFlags: vi.fn(),
  resolveCodFlag: vi.fn(),
}));

const open = async (params: Record<string, string>) =>
  render(await CodFlagsPage({ searchParams: Promise.resolve(params) }));

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "a", name: "A", scopes });

beforeEach(() => {
  vi.clearAllMocks();
  as("cod_flag.view");
  vi.mocked(listCodFlags).mockResolvedValue({
    status: "ok",
    rows: [],
    nextCursor: "",
  });
});
afterEach(cleanup);

describe("the page of the seller flags", () => {
  it.each([
    [{}, "OPEN", ""],
    [{ status: "resolved", cursor: "c1" }, "RESOLVED", "c1"],
    [{ status: "evil" }, "OPEN", ""],
  ])("reads %o as %s", async (params, status, cursor) => {
    await open(params);
    expect(listCodFlags).toHaveBeenCalledWith(status, cursor);
  });

  it("shows the retry text when the list fails", async () => {
    vi.mocked(listCodFlags).mockResolvedValue({ status: "unavailable" });
    await open({});
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách cảnh báo hoàn tiền COD. Vui lòng thử lại sau.",
    );
  });

  it("refuses without cod_flag.view and calls nothing", async () => {
    as("admin");
    await open({});
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listCodFlags).not.toHaveBeenCalled();
  });

  it("shows the refusal of the gateway and sends an expired session to the login", async () => {
    vi.mocked(listCodFlags).mockResolvedValue({ status: "forbidden" });
    await open({});
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    vi.mocked(listCodFlags).mockResolvedValue({ status: "unauthenticated" });
    await open({});
    expect(redirectGuestToLogin).toHaveBeenCalled();
  });
});

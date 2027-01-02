import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resolveCodFlag } from "@/lib/gateway/codFlags";
import { getPrincipal } from "@/lib/gateway/session";

import { resolveCodFlagAction } from "./codFlagActions";

vi.mock("@/lib/gateway/codFlags", () => ({ resolveCodFlag: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "a1",
    name: "root",
    scopes: ["cod_flag.decide"],
  });
  vi.mocked(resolveCodFlag).mockResolvedValue("ok");
});

describe("resolveCodFlagAction", () => {
  it.each([
    ["DISMISSED", "Đã bỏ qua cảnh báo."],
    ["ACTIONED", "Đã ghi nhận cảnh báo là đã xử lý."],
  ] as const)(
    "closes a flag as %s and reloads the list",
    async (o, message) => {
      expect(await resolveCodFlagAction("f1", o, "  ghi chú ")).toEqual({
        ok: true,
        message,
      });
      expect(resolveCodFlag).toHaveBeenCalledWith("f1", o, "ghi chú");
      expect(revalidatePath).toHaveBeenCalledWith("/admin/cod-flags");
    },
  );

  it.each([
    ["", "DISMISSED", "x"],
    ["f1", "CLOSED", "x"],
    ["f1", "DISMISSED", "  "],
    ["f1", "DISMISSED", "ạ".repeat(501)],
    ["f1", "DISMISSED", null],
  ])("refuses %s %s %s without a gateway call", async (id, outcome, note) => {
    const res = await resolveCodFlagAction(id, outcome as never, note as never);
    expect(res.ok).toBe(false);
    expect(resolveCodFlag).not.toHaveBeenCalled();
  });

  it("refuses a caller without cod_flag.decide and sends a guest to the login", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u",
      name: "b",
      scopes: ["admin"],
    });
    expect(await resolveCodFlagAction("f1", "DISMISSED", "x")).toEqual({
      ok: false,
      error: "Bạn không có quyền thực hiện thao tác này.",
    });
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(resolveCodFlagAction("f1", "DISMISSED", "x")).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(resolveCodFlag).not.toHaveBeenCalled();
  });

  it("reports a flag closed elsewhere and reloads the list", async () => {
    vi.mocked(resolveCodFlag).mockResolvedValue("handled");
    expect(await resolveCodFlagAction("f1", "ACTIONED", "x")).toEqual({
      ok: false,
      handled: true,
      error: "Cảnh báo này đã được xử lý. Hãy tải lại trang.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/cod-flags");
  });

  it("keeps the flag when the audit log is down", async () => {
    vi.mocked(resolveCodFlag).mockResolvedValue("unavailable");
    expect(await resolveCodFlagAction("f1", "ACTIONED", "x")).toEqual({
      ok: false,
      error:
        "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

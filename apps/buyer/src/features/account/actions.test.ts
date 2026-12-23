import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { revokeSession } from "@/lib/gateway/sessions";

import { revokeSessionAction } from "./actions";

vi.mock("@/lib/gateway/sessions", () => ({ revokeSession: vi.fn() }));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("revokeSessionAction", () => {
  it("revokes, revalidates the security page and returns ok", async () => {
    vi.mocked(revokeSession).mockResolvedValue(undefined);
    await expect(revokeSessionAction("s1")).resolves.toEqual({ ok: true });
    expect(revokeSession).toHaveBeenCalledWith("s1");
    expect(revalidatePath).toHaveBeenCalledWith("/account/security");
  });

  it("resolves with { ok: false, error } when the gateway throws", async () => {
    vi.mocked(revokeSession).mockRejectedValue(new Error("gateway down"));
    await expect(revokeSessionAction("s1")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resendEmailVerification, setMyEmail } from "@/lib/gateway/account";
import { revokeSession } from "@/lib/gateway/sessions";

import {
  resendEmailAction,
  revokeSessionAction,
  setEmailAction,
} from "./actions";

vi.mock("@/lib/gateway/account", () => ({
  setMyEmail: vi.fn(),
  resendEmailVerification: vi.fn(),
}));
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

describe("setEmailAction", () => {
  it("sends the trimmed address with the password and revalidates the page", async () => {
    vi.mocked(setMyEmail).mockResolvedValue(undefined);
    await expect(setEmailAction(" new@example.com ", "pw")).resolves.toEqual({
      ok: true,
    });
    expect(setMyEmail).toHaveBeenCalledWith("new@example.com", "pw");
    expect(revalidatePath).toHaveBeenCalledWith("/account/security");
  });

  it.each([
    [Code.PermissionDenied, "Mật khẩu không đúng."],
    [Code.InvalidArgument, "Email hoặc mật khẩu không hợp lệ."],
    [
      Code.ResourceExhausted,
      "Bạn đã yêu cầu quá nhiều email. Vui lòng thử lại sau.",
    ],
    [
      Code.Unauthenticated,
      "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
    ],
    [Code.Unavailable, GENERIC],
  ])("maps the refusal %s to its message", async (code, error) => {
    vi.mocked(setMyEmail).mockRejectedValue(new ConnectError("raw", code));
    await expect(setEmailAction("new@example.com", "pw")).resolves.toEqual({
      ok: false,
      error,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("resendEmailAction", () => {
  it("asks for a new link", async () => {
    vi.mocked(resendEmailVerification).mockResolvedValue(undefined);
    await expect(resendEmailAction()).resolves.toEqual({ ok: true });
  });

  it("refreshes the page when no address is pending any more", async () => {
    vi.mocked(resendEmailVerification).mockRejectedValue(
      new ConnectError("raw", Code.FailedPrecondition),
    );
    await expect(resendEmailAction()).resolves.toEqual({
      ok: false,
      error: "Không có email nào đang chờ xác nhận.",
    });
    expect(revalidatePath).toHaveBeenCalledWith("/account/security");
  });
});

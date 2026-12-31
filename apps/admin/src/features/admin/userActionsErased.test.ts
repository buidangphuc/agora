import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { Code, ConnectError } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { makeClients } from "@/lib/gateway/client";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { setUserStatusAction } from "./userActions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({ id: "a1", name: "root", scopes: ["user.set_status"] }),
  getToken: () => "test-token",
}));

const OWN_OR_ADMIN =
  "Không thể thay đổi trạng thái của chính bạn hoặc của một quản trị viên khác.";

it.each([
  [
    "USER_ERASED",
    "identity.platform",
    "Tài khoản này đã bị xóa; không thể thay đổi trạng thái.",
  ],
  ["USER_ERASED", "other.platform", OWN_OR_ADMIN],
  ["NEW", "identity.platform", OWN_OR_ADMIN],
])("a refusal with the reason %s of %s has its text", async (...row) => {
  const [reason, domain, text] = row;
  const refused = new ConnectError("raw", Code.FailedPrecondition, undefined, [
    new ErrorInfo({ reason, domain }),
  ]);
  vi.mocked(makeClients).mockReturnValue({
    accountAdmin: { setUserStatus: vi.fn().mockRejectedValue(refused) },
  } as never);
  const form = new FormData();
  form.set("userId", "u-1");
  form.set("status", "banned");
  form.set("reason", String(UserStatusReason.FRAUD));
  expect(await setUserStatusAction(form)).toEqual({ ok: false, error: text });
});

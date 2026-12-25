import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resetPassword } from "@/lib/gateway/account";

vi.mock("@/lib/gateway/account", () => ({ resetPassword: vi.fn() }));

import { resetPasswordAction } from "./actions";

beforeEach(() => vi.clearAllMocks());

describe("resetPasswordAction", () => {
  it("sets the password with the token of the link", async () => {
    vi.mocked(resetPassword).mockResolvedValue(undefined);
    await expect(resetPasswordAction("tok", "new-pass")).resolves.toBe("reset");
    expect(resetPassword).toHaveBeenCalledWith("tok", "new-pass");
  });

  it("tells a refused link from an outage", async () => {
    vi.mocked(resetPassword).mockRejectedValueOnce(
      new ConnectError("invalid or expired token", Code.InvalidArgument),
    );
    await expect(resetPasswordAction("tok", "new-pass")).resolves.toBe(
      "invalid",
    );
    vi.mocked(resetPassword).mockRejectedValueOnce(
      new ConnectError("down", Code.Unavailable),
    );
    await expect(resetPasswordAction("tok", "new-pass")).resolves.toBe(
      "failed",
    );
  });
});

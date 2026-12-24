import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { confirmEmail } from "@/lib/gateway/account";

vi.mock("@/lib/gateway/account", () => ({ confirmEmail: vi.fn() }));

import { confirmEmailAction } from "./actions";

beforeEach(() => vi.clearAllMocks());

describe("confirmEmailAction", () => {
  it("confirms the address of the link", async () => {
    vi.mocked(confirmEmail).mockResolvedValue(undefined);
    await expect(confirmEmailAction("tok")).resolves.toBe("confirmed");
    expect(confirmEmail).toHaveBeenCalledWith("tok");
  });

  it("tells a refused link from an outage", async () => {
    vi.mocked(confirmEmail).mockRejectedValueOnce(
      new ConnectError("invalid or expired link", Code.InvalidArgument),
    );
    await expect(confirmEmailAction("tok")).resolves.toBe("invalid");
    vi.mocked(confirmEmail).mockRejectedValueOnce(
      new ConnectError("down", Code.Unavailable),
    );
    await expect(confirmEmailAction("tok")).resolves.toBe("failed");
  });
});

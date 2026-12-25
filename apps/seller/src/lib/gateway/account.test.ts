import { beforeEach, describe, expect, it, vi } from "vitest";

const getMyAccount = vi.hoisted(() => vi.fn());

vi.mock("./client.js", () => ({
  makeClients: () => ({ auth: { getMyAccount } }),
}));
vi.mock("./session.js", () => ({ getToken: () => "t" }));

import { getAccountName } from "./account.js";

beforeEach(() => vi.clearAllMocks());

describe("getAccountName", () => {
  it("returns the trimmed display name within 2 seconds", async () => {
    getMyAccount.mockResolvedValue({ displayName: " An " });
    await expect(getAccountName()).resolves.toBe("An");
    expect(getMyAccount).toHaveBeenCalledWith({}, { timeoutMs: 2000 });
  });

  it("an account without a name or an answer suggests nothing", async () => {
    getMyAccount.mockResolvedValue({ displayName: "" });
    await expect(getAccountName()).resolves.toBe("");
    getMyAccount.mockRejectedValue(new Error("down"));
    await expect(getAccountName()).resolves.toBe("");
  });
});

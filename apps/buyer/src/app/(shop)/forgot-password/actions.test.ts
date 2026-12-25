import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { requestPasswordReset } from "@/lib/gateway/account";

vi.mock("@/lib/gateway/account", () => ({ requestPasswordReset: vi.fn() }));

import { requestResetAction } from "./actions";
import { ACCOUNT_FIELD } from "./field";

const initial = { status: "idle", account: "" } as const;

function form(account: string): FormData {
  const data = new FormData();
  data.set(ACCOUNT_FIELD.name, account);
  return data;
}

beforeEach(() => vi.clearAllMocks());

describe("requestResetAction", () => {
  it("asks for a link and tells only that the request went out", async () => {
    vi.mocked(requestPasswordReset).mockResolvedValue(undefined);
    await expect(requestResetAction(initial, form(" alice "))).resolves.toEqual(
      { status: "sent", account: "alice" },
    );
    expect(requestPasswordReset).toHaveBeenCalledWith("alice");
  });

  it("sends nothing for an empty field", async () => {
    await expect(requestResetAction(initial, form("  "))).resolves.toEqual({
      status: "missing",
      account: "",
    });
    expect(requestPasswordReset).not.toHaveBeenCalled();
  });

  it("reports every refusal and outage alike", async () => {
    for (const code of [
      Code.InvalidArgument,
      Code.ResourceExhausted,
      Code.Unavailable,
    ]) {
      vi.mocked(requestPasswordReset).mockRejectedValueOnce(
        new ConnectError("no", code),
      );
      await expect(requestResetAction(initial, form("alice"))).resolves.toEqual(
        { status: "failed", account: "alice" },
      );
    }
  });
});

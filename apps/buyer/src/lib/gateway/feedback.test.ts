import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import { recordAssistantFeedback } from "./feedback.js";
import { getToken } from "./session.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubFeedback(rpc: ReturnType<typeof vi.fn>) {
  vi.mocked(makeClients).mockReturnValue({
    feedback: { recordAssistantFeedback: rpc },
  } as never);
  return rpc;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getToken).mockReturnValue("test-token");
});

describe("feedback gateway wrapper", () => {
  it("Thumbs up sends the reply id and helpful true", async () => {
    const rpc = stubFeedback(vi.fn().mockResolvedValue({ stored: true }));
    const res = await recordAssistantFeedback("req-1", true);
    expect(rpc).toHaveBeenCalledTimes(1);
    expect(rpc).toHaveBeenCalledWith({ requestId: "req-1", helpful: true });
    expect(res).toEqual({ stored: true });
  });

  it("Thumbs down sends the reply id and helpful false", async () => {
    const rpc = stubFeedback(vi.fn().mockResolvedValue({ stored: true }));
    await recordAssistantFeedback("req-2", false);
    expect(rpc).toHaveBeenCalledWith({ requestId: "req-2", helpful: false });
  });

  it("A response with stored false is returned as a plain view, not an error", async () => {
    stubFeedback(vi.fn().mockResolvedValue({ stored: false }));
    await expect(recordAssistantFeedback("req-1", true)).resolves.toEqual({
      stored: false,
    });
  });

  it("builds the client with the caller's session token", async () => {
    stubFeedback(vi.fn().mockResolvedValue({ stored: true }));
    await recordAssistantFeedback("req-1", true);
    expect(makeClients).toHaveBeenCalledWith("test-token");
  });

  it("The Server Action rejects a call without a session: no gateway call is made", async () => {
    vi.mocked(getToken).mockReturnValue(undefined as never);
    const rpc = stubFeedback(vi.fn().mockResolvedValue({ stored: true }));
    await expect(recordAssistantFeedback("req-1", true)).rejects.toThrow();
    expect(rpc).not.toHaveBeenCalled();
  });

  it("propagates RPC errors (no local catch)", async () => {
    stubFeedback(vi.fn().mockRejectedValue(new Error("eval down")));
    await expect(recordAssistantFeedback("req-1", true)).rejects.toThrow(
      "eval down",
    );
  });
});

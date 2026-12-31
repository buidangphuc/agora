import { XuEntryKind } from "@fe-platform/contract/platform/promotion/v1/xu_pb";
import type { VerificationStatus } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import { listKycSubmissions } from "./kyc.js";
import { getXuLiability } from "./xu.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

beforeEach(() => vi.clearAllMocks());

describe("values that this build does not know", () => {
  it("does not read an unknown KYC status as pending", async () => {
    vi.mocked(makeClients).mockReturnValue({
      verification: {
        listKycSubmissions: vi.fn().mockResolvedValue({
          submissions: [{ id: "k1", status: 99 as VerificationStatus }],
        }),
      },
    } as never);
    const res = await listKycSubmissions("PENDING", "");
    expect(res.status === "ok" && res.items[0].status).toBe("UNKNOWN");
  });

  it("does not read an unknown xu source as another source", async () => {
    vi.mocked(makeClients).mockReturnValue({
      xu: {
        getXuLiability: vi.fn().mockResolvedValue({
          earned: [{ kind: 99 as XuEntryKind, amountXu: 5n }],
        }),
      },
    } as never);
    const res = await getXuLiability();
    expect(res?.earned[0].source).toBe("UNKNOWN");
  });
});

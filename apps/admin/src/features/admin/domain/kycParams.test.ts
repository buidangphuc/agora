import { describe, expect, it } from "vitest";

import { kycHref, parseKycParams, parseKycStatus } from "./kycParams";

describe("kyc queue params", () => {
  it("kyc status falls back to PENDING and cursor is capped at 256 (KYC queue: Unknown status or oversized cursor falls back)", () => {
    expect(parseKycStatus("bogus")).toBe("PENDING");
    expect(parseKycStatus(undefined)).toBe("PENDING");
    expect(parseKycStatus("")).toBe("PENDING");
    expect(parseKycStatus("OPEN")).toBe("PENDING");
    const p = parseKycParams({ status: "bogus", cursor: "x".repeat(300) });
    expect(p.status).toBe("PENDING");
    expect(p.cursor).toHaveLength(256);
  });

  it("accepts PENDING, VERIFIED and REJECTED case-insensitively (KYC queue: Unknown status or oversized cursor falls back)", () => {
    expect(parseKycStatus("PENDING")).toBe("PENDING");
    expect(parseKycStatus("verified")).toBe("VERIFIED");
    expect(parseKycStatus("Rejected")).toBe("REJECTED");
    expect(parseKycStatus("  REJECTED ")).toBe("REJECTED");
    expect(parseKycStatus(["verified", "REJECTED"])).toBe("VERIFIED");
  });

  it("links the page of the queue with its status and cursor", () => {
    expect(kycHref("REJECTED")).toBe("/admin/kyc?status=rejected");
    expect(kycHref("PENDING", "c 1")).toBe(
      "/admin/kyc?status=pending&cursor=c+1",
    );
  });
});

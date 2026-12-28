import { describe, expect, it } from "vitest";

import { parseCasesParams, parseKycStatus } from "./casesParams";

// Contract under test (implementer creates src/features/admin/casesParams.ts):
//   parseCasesParams(searchParams) -> { tab: "reports" | "queue",
//     status: "OPEN" | "ACTIONED" | "DISMISSED", cursor: string }
// Never throws; unknown values fall back; arrays take the first element;
// strings are trimmed; cursor is capped at 256 characters.

describe("parseCasesParams", () => {
  it("defaults to the reports tab with status OPEN (Moderation UI: Default tab is reports with status OPEN)", () => {
    expect(parseCasesParams({})).toEqual({
      tab: "reports",
      status: "OPEN",
      cursor: "",
    });
  });

  it("falls back on unknown tab and status (Moderation UI: Unknown tab or status falls back)", () => {
    expect(parseCasesParams({ tab: "evil", status: "bogus" })).toEqual({
      tab: "reports",
      status: "OPEN",
      cursor: "",
    });
  });

  it("accepts the queue tab and each report status (Moderation UI: Unknown tab or status falls back)", () => {
    expect(parseCasesParams({ tab: "queue" }).tab).toBe("queue");
    expect(parseCasesParams({ tab: "cod" }).tab).toBe("reports");
    expect(parseCasesParams({ status: "ACTIONED" }).status).toBe("ACTIONED");
    expect(parseCasesParams({ status: "DISMISSED" }).status).toBe("DISMISSED");
    expect(parseCasesParams({ status: "OPEN" }).status).toBe("OPEN");
  });

  it("takes the first element of an array value and trims (Moderation UI: Unknown tab or status falls back)", () => {
    const p = parseCasesParams({
      tab: ["queue", "reports"],
      status: ["DISMISSED", "OPEN"],
      cursor: ["  20  ", "40"],
    });
    expect(p).toEqual({ tab: "queue", status: "DISMISSED", cursor: "20" });
  });

  it("caps the cursor at 256 characters (Moderation UI: Unknown tab or status falls back)", () => {
    expect(parseCasesParams({ cursor: "x".repeat(300) }).cursor).toHaveLength(
      256,
    );
    expect(parseCasesParams({ cursor: "   " }).cursor).toBe("");
  });
});

// Contract (implementer extends casesParams.ts): CasesTab gains "kyc";
//   parseKycStatus(raw: string | string[] | undefined) -> "PENDING" | "VERIFIED" | "REJECTED"
// PENDING is the default, VERIFIED/REJECTED are case-insensitive, trimmed, first array element,
// anything else falls back to PENDING. Never throws.
describe("kyc tab params", () => {
  it("kyc status falls back to PENDING and cursor is capped at 256 (KYC queue: Unknown status or oversized cursor falls back)", () => {
    expect(parseKycStatus("bogus")).toBe("PENDING");
    expect(parseKycStatus(undefined)).toBe("PENDING");
    expect(parseKycStatus("")).toBe("PENDING");
    expect(parseKycStatus("OPEN")).toBe("PENDING");
    const p = parseCasesParams({
      tab: "kyc",
      status: "bogus",
      cursor: "y".repeat(300),
    });
    expect(p.tab).toBe("kyc");
    expect(p.cursor).toHaveLength(256);
  });

  it("parses tab=kyc (KYC queue: Unknown status or oversized cursor falls back)", () => {
    expect(parseCasesParams({ tab: "kyc" }).tab).toBe("kyc");
    expect(parseCasesParams({ tab: ["kyc", "queue"] }).tab).toBe("kyc");
  });

  it("accepts PENDING, VERIFIED and REJECTED case-insensitively (KYC queue: Unknown status or oversized cursor falls back)", () => {
    expect(parseKycStatus("PENDING")).toBe("PENDING");
    expect(parseKycStatus("verified")).toBe("VERIFIED");
    expect(parseKycStatus("Rejected")).toBe("REJECTED");
    expect(parseKycStatus("  REJECTED ")).toBe("REJECTED");
    expect(parseKycStatus(["verified", "REJECTED"])).toBe("VERIFIED");
  });
});

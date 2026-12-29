import { describe, expect, it } from "vitest";

import { parseCasesParams } from "./casesParams";

describe("parseCasesParams", () => {
  it("defaults to the disputes tab", () => {
    expect(parseCasesParams({})).toEqual({ tab: "disputes", cursor: "" });
  });

  it("falls back on an unknown or moved tab", () => {
    for (const tab of ["evil", "reports", "queue", "kyc", "cod"])
      expect(parseCasesParams({ tab }).tab).toBe("disputes");
    expect(parseCasesParams({ tab: "referral" }).tab).toBe("referral");
  });

  it("takes the first element of an array value and trims", () => {
    expect(
      parseCasesParams({
        tab: ["referral", "disputes"],
        cursor: ["  20  ", "40"],
      }),
    ).toEqual({ tab: "referral", cursor: "20" });
  });

  it("caps the cursor at 256 characters", () => {
    expect(parseCasesParams({ cursor: "x".repeat(300) }).cursor).toHaveLength(
      256,
    );
    expect(parseCasesParams({ cursor: "   " }).cursor).toBe("");
  });
});

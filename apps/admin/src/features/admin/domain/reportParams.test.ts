import { describe, expect, it } from "vitest";

import { parseReportParams } from "./reportParams";

describe("parseReportParams", () => {
  it("defaults to status OPEN and falls back on an unknown status", () => {
    expect(parseReportParams({})).toEqual({ status: "OPEN", cursor: "" });
    expect(parseReportParams({ status: "bogus" }).status).toBe("OPEN");
  });

  it("accepts each status, the first value of an array, and caps the cursor", () => {
    expect(parseReportParams({ status: "ACTIONED" }).status).toBe("ACTIONED");
    expect(
      parseReportParams({
        status: ["DISMISSED", "OPEN"],
        cursor: ["  20  ", "40"],
      }),
    ).toEqual({ status: "DISMISSED", cursor: "20" });
    expect(parseReportParams({ cursor: "x".repeat(300) }).cursor).toHaveLength(
      256,
    );
  });
});

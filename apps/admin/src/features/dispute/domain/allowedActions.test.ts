import type { ViewDispute } from "@/lib/gateway/disputes";
import { describe, expect, it } from "vitest";
import { allowedDisputeActions } from "./allowedActions";

function dispute(over: Partial<ViewDispute> = {}): ViewDispute {
  return {
    id: "d1",
    orderId: "o1",
    claimantId: "u1",
    defendantId: "u2",
    reason: "r",
    resolution: "",
    returnId: "",
    evidenceUrls: [],
    status: "OPEN",
    ruling: "",
    awardedValue: 0,
    awardLimit: 0,
    awardFixed: false,
    createdAt: "",
    ...over,
  };
}

describe("allowedDisputeActions (Scenario: Actions offered per status)", () => {
  it("offers the server state machine only", () => {
    expect(allowedDisputeActions(dispute({ status: "OPEN" }))).toEqual([
      "investigate",
      "reject",
    ]);
    expect(allowedDisputeActions(dispute({ status: "INVESTIGATING" }))).toEqual(
      ["note", "resolve", "reject"],
    );
    expect(allowedDisputeActions(dispute({ status: "RESOLVED" }))).toEqual([]);
    expect(allowedDisputeActions(dispute({ status: "REJECTED" }))).toEqual([]);
    for (const status of ["OPEN", "INVESTIGATING"] as const) {
      expect(allowedDisputeActions(dispute({ status }), true)).toEqual([
        "reject",
      ]);
    }
    expect(
      allowedDisputeActions(dispute({ status: "RESOLVED" }), true),
    ).toEqual([]);
  });

  it("never offers resolve on an OPEN dispute (Scenario: Actions offered per status)", () => {
    expect(allowedDisputeActions(dispute({ status: "OPEN" }))).not.toContain(
      "resolve",
    );
  });

  it("does not depend on return_id (Scenario: Actions offered per status)", () => {
    expect(
      allowedDisputeActions(dispute({ status: "OPEN", returnId: "r1" })),
    ).toEqual(["investigate", "reject"]);
    expect(
      allowedDisputeActions(
        dispute({ status: "INVESTIGATING", returnId: "r1" }),
      ),
    ).toEqual(["note", "resolve", "reject"]);
  });
});

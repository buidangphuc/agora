import { describe, expect, it } from "vitest";
import { EVAL_LABEL_SCOPE, canLabel, isAdmin, isLabelerOnly } from "./scopes";
import type { SessionPrincipal } from "./session";

function principal(scopes: string[]): SessionPrincipal {
  return { id: "u1", name: "n", scopes };
}

describe("eval scope helpers", () => {
  it("Labeling UI: A labeler's shell shows only the labelling screen: labeler holds eval.label without admin", () => {
    const p = principal([EVAL_LABEL_SCOPE]);
    expect(EVAL_LABEL_SCOPE).toBe("eval.label");
    expect(canLabel(p)).toBe(true);
    expect(isAdmin(p)).toBe(false);
    expect(isLabelerOnly(p)).toBe(true);
  });

  it("Labeling UI: An admin can label too: admin with eval.label is not labeler-only", () => {
    const p = principal(["admin", "eval.label"]);
    expect(canLabel(p)).toBe(true);
    expect(isAdmin(p)).toBe(true);
    expect(isLabelerOnly(p)).toBe(false);
  });

  it("Labeling UI: A buyer account is refused on the labelling screen: neither scope", () => {
    const p = principal(["listing.read"]);
    expect(canLabel(p)).toBe(false);
    expect(isAdmin(p)).toBe(false);
    expect(isLabelerOnly(p)).toBe(false);
  });

  it("Labeling UI: A buyer account is refused on the labelling screen: empty scopes", () => {
    const p = principal([]);
    expect(canLabel(p)).toBe(false);
    expect(isLabelerOnly(p)).toBe(false);
  });

  it("Labeling UI: An admin can label too: admin alone may label", () => {
    const p = principal(["admin"]);
    expect(canLabel(p)).toBe(true);
    expect(isLabelerOnly(p)).toBe(false);
  });

  it("Labeling UI: A labeler's shell shows only the labelling screen: scope match is exact", () => {
    expect(canLabel(principal(["eval.labeler", "eval"]))).toBe(false);
  });
});

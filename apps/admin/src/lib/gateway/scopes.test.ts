import { describe, expect, it } from "vitest";
import { EVAL_LABEL_SCOPE, canLabel } from "./scopes";
import type { SessionPrincipal } from "./session";

function principal(scopes: string[]): SessionPrincipal {
  return { id: "u1", name: "n", scopes };
}

describe("eval scope helpers", () => {
  it("Labeling UI: A labeler's shell shows only the labelling screen: labeler holds eval.label", () => {
    expect(EVAL_LABEL_SCOPE).toBe("eval.label");
    expect(canLabel(principal([EVAL_LABEL_SCOPE]))).toBe(true);
  });

  it("Labeling UI: A buyer account is refused on the labelling screen: without the scope", () => {
    expect(canLabel(principal(["listing.read"]))).toBe(false);
    expect(canLabel(principal([]))).toBe(false);
  });

  it("Labeling UI: A buyer account is refused on the labelling screen: admin alone opens nothing", () => {
    expect(canLabel(principal(["admin"]))).toBe(false);
  });

  it("Labeling UI: A labeler's shell shows only the labelling screen: scope match is exact", () => {
    expect(canLabel(principal(["eval.labeler", "eval"]))).toBe(false);
  });
});

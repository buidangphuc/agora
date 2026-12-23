import { describe, expect, it } from "vitest";
import { ADMIN_NAV, LABEL_HOME, visibleNav } from "./nav";

describe("scope-aware nav", () => {
  it("Labeling UI: A labeler's shell shows only the labelling screen: labeler nav has no admin links", () => {
    const items = visibleNav(["eval.label"]);
    expect(items.length).toBeGreaterThan(0);
    expect(items.some((i) => i.href.startsWith("/admin"))).toBe(false);
    expect(items.map((i) => i.href)).toEqual([LABEL_HOME]);
    expect(LABEL_HOME).toBe("/label");
  });

  it("Labeling UI: An admin can label too: admin nav also offers the labelling link", () => {
    const items = visibleNav(["admin", "eval.label"]);
    const hrefs = items.map((i) => i.href);
    for (const a of ADMIN_NAV) expect(hrefs).toContain(a.href);
    expect(hrefs).toContain("/label");
  });

  it("Labeling UI: A labeler's shell shows only the labelling screen: no scopes yields no links", () => {
    expect(visibleNav([])).toEqual([]);
  });

  it("Labeling UI: An admin can label too: unscoped call keeps the admin nav", () => {
    expect(visibleNav().map((i) => i.href)).toEqual(
      ADMIN_NAV.map((i) => i.href),
    );
  });
});

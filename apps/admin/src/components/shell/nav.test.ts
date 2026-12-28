import { describe, expect, it } from "vitest";

import { menuFor } from "@/domain/areas";

const hrefs = (scopes: string[]) =>
  menuFor(scopes).flatMap((a) => a.pages.map((p) => p.path));

describe("scope-aware nav", () => {
  it("Labeling UI: A labeler's shell shows only the labelling screen: labeler nav has no admin links", () => {
    expect(hrefs(["eval.label"])).toEqual(["/label"]);
  });

  it("Labeling UI: An admin can label too: admin nav also offers the labelling link", () => {
    const all = hrefs(["admin", "eval.label", "user.view"]);
    expect(all).toContain("/admin/users");
    expect(all).toContain("/label");
  });

  it("Labeling UI: A labeler's shell shows only the labelling screen: no scopes yields no links", () => {
    expect(hrefs([])).toEqual([]);
  });
});

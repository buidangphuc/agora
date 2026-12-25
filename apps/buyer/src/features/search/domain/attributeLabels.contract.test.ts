import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { GROUP_LABELS } from "./attributeLabels";

const groups: string[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../../../contracts/testdata/facet-groups.json"),
    "utf8",
  ),
);

describe("the facet groups of the tag classifier", () => {
  it("all have a Vietnamese title, and no other group has one", () => {
    expect([...GROUP_LABELS.keys()].sort()).toEqual(groups);
  });
});

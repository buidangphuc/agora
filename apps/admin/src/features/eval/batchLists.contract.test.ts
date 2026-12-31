import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { CRITERIA, FEATURES } from "./batchLists";

const shared = (name: string): string[] =>
  JSON.parse(
    readFileSync(
      join(__dirname, "../../../../../contracts/testdata", name),
      "utf8",
    ),
  ) as string[];

describe("the lists of a labelling batch", () => {
  it("holds the shared criteria and features", () => {
    expect(CRITERIA.map(([value]) => value)).toEqual(
      shared("judge-criteria.json"),
    );
    expect(FEATURES.map(([value]) => value)).toEqual(
      shared("assistant-features.json"),
    );
  });
});

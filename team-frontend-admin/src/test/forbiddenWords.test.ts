import { describe, expect, it } from "vitest";

import { forbiddenMatches } from "./forbiddenWords";

describe("forbiddenMatches", () => {
  it("matches whole words case-insensitively", () => {
    expect(forbiddenMatches("The Judge and a model")).toEqual([
      "Judge",
      "model",
    ]);
  });

  it("ignores words embedded in longer words", () => {
    expect(forbiddenMatches("armchair evaluation controller")).toEqual([]);
  });
});

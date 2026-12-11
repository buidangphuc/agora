import { describe, expect, it } from "vitest";

import {
  MODERATION_FORBIDDEN_WORDS,
  forbiddenMatches,
  visibleText,
} from "./forbiddenWords";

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

  it("applies the moderation word list including multi-word entries", () => {
    expect(
      forbiddenMatches(
        "Pass, AI Quality, Passport",
        MODERATION_FORBIDDEN_WORDS,
      ),
    ).toEqual(["AI Quality", "Pass"]);
  });
});

describe("visibleText", () => {
  it("drops script and style content and ignores attributes", () => {
    const root = document.createElement("div");
    root.innerHTML =
      '<p class="judge" title="model">Xin chào</p><script>judge()</script><style>.model{}</style>';
    expect(visibleText(root)).toBe("Xin chào");
  });
});

import { describe, expect, it } from "vitest";

import { imageUrl } from "./image-url";

const BASE = "https://media.test/images";

describe("imageUrl", () => {
  it.each([BASE, `${BASE}/`])("joins the base %s and the key", (base) => {
    expect(imageUrl(base, "a/b.png")).toBe("https://media.test/images/a/b.png");
  });

  it("keeps a full URL and gives nothing for an empty key", () => {
    expect(imageUrl(BASE, "https://cdn.test/x.png")).toBe(
      "https://cdn.test/x.png",
    );
    expect(imageUrl(BASE, "http://cdn.test/x.png")).toBe(
      "http://cdn.test/x.png",
    );
    expect(imageUrl(BASE, "")).toBe("");
  });
});

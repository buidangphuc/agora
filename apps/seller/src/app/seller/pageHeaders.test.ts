import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const root = join(__dirname);

const pages = readdirSync(root, { recursive: true, encoding: "utf8" }).filter(
  (file) => file.endsWith("page.tsx"),
);

describe("seller page titles", () => {
  it("every seller page draws its title with PageHeader", () => {
    expect(pages.length).toBeGreaterThan(10);
    const without = pages.filter((file) => {
      const source = readFileSync(join(root, file), "utf8");
      return !source.includes("<PageHeader") || source.includes("<h1");
    });
    expect(without).toEqual([]);
  });
});

import { readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const APP_DIR = dirname(fileURLToPath(import.meta.url));

function pages(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return pages(full);
    return name === "page.tsx" ? [full] : [];
  });
}

const NO_REFERRER = /\breferrer\s*:\s*["']no-referrer["']/;

describe("referrer metadata", () => {
  it("every page with a screen and the root declare no-referrer", () => {
    const screens = pages(APP_DIR).filter(
      (f) => f !== join(APP_DIR, "page.tsx"),
    );
    expect(screens.length).toBeGreaterThanOrEqual(7);
    const missing = [...screens, join(APP_DIR, "layout.tsx")]
      .filter((f) => !NO_REFERRER.test(readFileSync(f, "utf8")))
      .map((f) => relative(APP_DIR, f));
    expect(missing).toEqual([]);
  });
});

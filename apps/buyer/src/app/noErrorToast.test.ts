import { readFileSync, readdirSync } from "node:fs";
import { join, relative } from "node:path";

import { describe, expect, it } from "vitest";

const src = join(__dirname, "..");

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return entry.name === "dev" ? [] : sources(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\./.test(entry.name)
      ? [path]
      : [];
  });
}

describe("errors of the buyer app", () => {
  it("are messages in place, never error toasts", () => {
    const withToast = sources(src)
      .filter((path) => /toast\.error\(/.test(readFileSync(path, "utf8")))
      .map((path) => relative(src, path));
    expect(withToast).toEqual([]);
  });
});

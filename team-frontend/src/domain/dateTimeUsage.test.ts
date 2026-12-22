// @vitest-environment node
import { readFileSync, readdirSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";

const SRC = join(__dirname, "..");
const ADAPTERS = join(
  __dirname,
  "../../../fe-platform/packages/ui/src/adapters",
);
const HELPER = join("domain", "dateTime.ts");
const DATE_FORMATTING =
  /toLocaleDateString|toLocaleTimeString|DateTimeFormat|new Date\([^;]*?\)\s*\.toLocaleString|toISOString\(\)\s*\.slice|7 \* 60 \* 60 \* 1000/;

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const path = join(dir, e.name);
    if (e.isDirectory()) return e.name === "generated" ? [] : sources(path);
    return /\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name)
      ? [path]
      : [];
  });
}

describe("date formatting", () => {
  it("lives only in the shared Vietnam-time helper", () => {
    const offenders = [...sources(SRC), ...sources(ADAPTERS)]
      .filter((f) => DATE_FORMATTING.test(readFileSync(f, "utf8")))
      .map((f) => relative(SRC, f))
      .filter((f) => f !== HELPER);
    expect(offenders).toEqual([]);
  });
});

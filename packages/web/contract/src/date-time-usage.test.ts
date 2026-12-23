import { readFileSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const SRC = dirname(fileURLToPath(import.meta.url));
const HELPER = "date-time.ts";
const DATE_FORMATTING =
  /toLocaleDateString|toLocaleTimeString|DateTimeFormat|new Date\([^;]*?\)\s*\.toLocaleString|toISOString\(\)\s*\.slice|7 \* 60 \* 60 \* 1000/;

const files = readdirSync(SRC, { recursive: true, encoding: "utf8" }).filter(
  (f) =>
    f.endsWith(".ts") &&
    !f.endsWith(".test.ts") &&
    !f.startsWith(join("generated", "")),
);

const formatsDates = (f: string) =>
  DATE_FORMATTING.test(readFileSync(join(SRC, f), "utf8"));

describe("date formatting in the contract package", () => {
  it("lives only in the shared date-time module", () => {
    expect(files).toContain(join("views", "orders.ts"));
    expect(files.filter(formatsDates)).toEqual([HELPER]);
  });
});

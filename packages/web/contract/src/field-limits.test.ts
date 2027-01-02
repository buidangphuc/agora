import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { FIELD_LIMITS } from "./field-limits";

const shared: unknown = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../contracts/testdata/field-limits.json"),
    "utf8",
  ),
);

describe("field limits", () => {
  it("are the limits that the services are tested against", () => {
    expect(FIELD_LIMITS).toEqual(shared);
  });
});

// @vitest-environment node
import { join } from "node:path";
import { describe, expect, it } from "vitest";

import { scanTree } from "@fe-platform/checks/tokens";

const adapters = join(
  __dirname,
  "../../../fe-platform/packages/ui/src/adapters",
);

describe("token lint gate", () => {
  it("finds no violation in the current source tree", () => {
    expect(scanTree(join(__dirname, ".."))).toEqual([]);
  });

  it("finds no violation in the shared UI facades", () => {
    expect(scanTree(adapters)).toEqual([]);
  });
});

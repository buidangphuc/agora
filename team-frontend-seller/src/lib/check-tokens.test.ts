// @vitest-environment node
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import { scanTree } from "@fe-platform/checks/tokens";

describe("seller source tree", () => {
  it("has no token lint violation", () => {
    expect(scanTree(fileURLToPath(new URL("..", import.meta.url)))).toEqual([]);
  });
});

// @vitest-environment node
import { existsSync, readFileSync } from "node:fs";
import { basename, join } from "node:path";
import { importsOf, walk } from "@fe-platform/checks";
import { describe, expect, it } from "vitest";

import config from "./tailwind.config";

const ADAPTER_DIR = join(__dirname, "../fe-platform/packages/ui/src/adapters");
const ADAPTER_IMPORT = /^@fe-platform\/ui\/adapters\/(\w+)$/;

function adaptersInUse(): Set<string> {
  const used = new Set<string>();
  const visit = (file: string) => {
    for (const { spec } of importsOf(readFileSync(file, "utf8"), file)) {
      const name =
        spec.match(ADAPTER_IMPORT)?.[1] ??
        (file.startsWith(ADAPTER_DIR) ? spec.match(/^\.\/(\w+)$/)?.[1] : null);
      if (!name || used.has(name)) continue;
      used.add(name);
      const next = join(ADAPTER_DIR, `${name}.tsx`);
      if (existsSync(next)) visit(next);
    }
  };
  for (const file of walk(join(__dirname, "src"))) visit(file);
  return used;
}

describe("Tailwind content", () => {
  it("leaves out no adapter that admin imports", () => {
    const left = (config.content as string[])
      .filter((glob) => /^!.*\/adapters\//.test(glob))
      .map((glob) => basename(glob).split(".")[0]);
    const used = adaptersInUse();
    expect(left).toContain("Radio");
    expect(used).toContain("Button");
    expect(left.filter((name) => used.has(name))).toEqual([]);
  });
});

// @vitest-environment node
import { spawnSync } from "node:child_process";
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

import { scanTree } from "@fe-platform/checks/tokens";

const script = join(__dirname, "../../scripts/check-tokens.mjs");
const run = (file: string) =>
  spawnSync(process.execPath, [file], { encoding: "utf8" });

describe("token lint gate", () => {
  it("finds no violation in the current source tree", () => {
    expect(scanTree(join(__dirname, ".."))).toEqual([]);
    const result = run(script);
    expect(result.stdout).toContain("token lint: 0 violation(s)");
    expect(result.status).toBe(0);
  });

  it("exits non-zero and names file, line and token for a new arbitrary value", () => {
    const root = realpathSync(mkdtempSync(join(tmpdir(), "token-lint-")));
    try {
      mkdirSync(join(root, "scripts"));
      mkdirSync(join(root, "src"));
      cpSync(script, join(root, "scripts/check-tokens.mjs"));
      symlinkSync(
        join(__dirname, "../../../node_modules"),
        join(root, "node_modules"),
      );
      writeFileSync(
        join(root, "src/Bad.tsx"),
        'export const Bad = () => <p className="text-[9px]">x</p>;\n',
      );
      expect(scanTree(join(root, "src"))).toEqual([
        { file: "src/Bad.tsx", line: 1, token: "text-[9px]" },
      ]);
      const result = run(join(root, "scripts/check-tokens.mjs"));
      expect(result.status).not.toBe(0);
      expect(result.stdout).toContain("src/Bad.tsx:1  text-[9px]");
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
});

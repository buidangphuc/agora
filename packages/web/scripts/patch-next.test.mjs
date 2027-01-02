import { spawnSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { repo, root } from "./lib.mjs";

const dirs = [];
afterEach(() => {
  for (const dir of dirs.splice(0))
    rmSync(dir, { recursive: true, force: true });
});

function run(script, cwd) {
  return spawnSync("node", [join(root, "scripts", script)], {
    cwd,
    encoding: "utf8",
  });
}

function appWithEmptyNext() {
  const dir = mkdtempSync(join(tmpdir(), "patch-next-"));
  dirs.push(dir);
  const next = join(dir, "node_modules/next");
  for (const sub of [
    "next-server",
    "react-dom/cjs",
    "react-dom-experimental/cjs",
  ])
    mkdirSync(join(next, "dist/compiled", sub), { recursive: true });
  writeFileSync(join(next, "package.json"), '{"name":"next"}');
  writeFileSync(join(dir, "package.json"), '{"name":"app"}');
  return dir;
}

describe("patch-next", () => {
  it.each(["apps/buyer", "apps/seller", "apps/admin", "apps/shipping"])(
    "patches the next that %s resolves, and is idempotent",
    (app) => {
      const cwd = join(repo, app);
      expect(run("patch-next.mjs", cwd).status).toBe(0);
      const again = run("patch-next.mjs", cwd);
      expect(again.status).toBe(0);
      expect(again.stdout).toContain("patch-react-dom-ping: already patched");
      expect(again.stdout).toContain(
        "patch-react-dom-boundary: already patched",
      );
      expect(again.stdout).toContain("patch-client-manifest: already patched");
      expect(again.stdout).toContain("patch-react-dom-replay: already patched");
      expect(again.stdout).not.toMatch(/: (patched|unknown) /);
    },
  );

  it("keeps a client component whose module id is 0 in the manifest", () => {
    const dir = appWithEmptyNext();
    const file = "build/webpack/plugins/flight-manifest-plugin.js";
    const paths = ["dist", "dist/esm"].map((d) =>
      join(dir, "node_modules/next", d, file),
    );
    for (const path of paths) {
      mkdirSync(join(path, ".."), { recursive: true });
      writeFileSync(
        path,
        "module.exports = (concatenatedModId) => {\n  if (concatenatedModId) {\n    return true;\n  }\n  return false;\n};\n",
      );
    }
    expect(run("patch-client-manifest.mjs", dir).status).toBe(0);
    for (const path of paths) {
      const module = { exports: undefined };
      new Function("module", readFileSync(path, "utf8"))(module);
      expect([0, 7, null].map(module.exports)).toEqual([true, true, false]);
    }
  });

  it.each([
    "patch-react-dom-ping.mjs",
    "patch-react-dom-boundary.mjs",
    "patch-client-manifest.mjs",
    "patch-react-dom-replay.mjs",
  ])("%s fails when it finds nothing to patch", (script) => {
    const out = run(script, appWithEmptyNext());
    expect(out.status).toBe(1);
    expect(out.stderr).toContain("nothing to patch");
  });
});

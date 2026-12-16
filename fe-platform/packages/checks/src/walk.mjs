import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

const SKIP = new Set(["node_modules", ".next", "generated", "dist"]);
const SOURCE = /\.(?:ts|tsx|mjs|js|jsx)$/;

export function* walk(dir) {
  for (const name of readdirSync(dir)) {
    if (SKIP.has(name)) continue;
    const full = join(dir, name);
    if (statSync(full).isDirectory()) yield* walk(full);
    else if (SOURCE.test(name)) yield full;
  }
}

export function read(file) {
  return readFileSync(file, "utf8");
}

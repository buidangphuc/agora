import { randomUUID } from "node:crypto";
import { renameSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";

export function nextCompiledDir(from = process.cwd()) {
  const require = createRequire(join(from, "package.json"));
  return join(dirname(require.resolve("next/package.json")), "dist/compiled");
}

export function replaceFile(file, text) {
  const tmp = `${file}.${randomUUID()}.tmp`;
  writeFileSync(tmp, text);
  renameSync(tmp, file);
}

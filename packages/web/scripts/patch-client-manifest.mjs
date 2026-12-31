#!/usr/bin/env node
import { existsSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { nextCompiledDir, replaceFile } from "./patch-lib.mjs";

const dist = dirname(nextCompiledDir());
const PLUGIN = "build/webpack/plugins/flight-manifest-plugin.js";
const BUGGY = "if (concatenatedModId) {";
const FIXED = "if (concatenatedModId !== null) {";

const files = [join(dist, PLUGIN), join(dist, "esm", PLUGIN)].filter(
  existsSync,
);
if (files.length === 0) {
  console.error(`patch-client-manifest: nothing to patch in ${dist}`);
  process.exit(1);
}

let failed = false;
for (const file of files) {
  const src = readFileSync(file, "utf8");
  let state = "unknown";
  if (src.includes(BUGGY)) {
    replaceFile(file, src.replaceAll(BUGGY, FIXED));
    state = "patched";
  } else if (src.includes(FIXED)) {
    state = "already patched";
  }
  console.log(`patch-client-manifest: ${state} ${relative(dist, file)}`);
  if (state === "unknown") failed = true;
}
if (failed) {
  console.error(
    "patch-client-manifest: the manifest plugin of Next changed; re-check whether a client component with module id 0 still leaves the manifest.",
  );
  process.exit(1);
}

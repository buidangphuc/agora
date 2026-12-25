import { readFileSync, readdirSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

import { importsOf } from "@fe-platform/checks";
import { describe, expect, it } from "vitest";

const SRC = dirname(fileURLToPath(import.meta.url));
const ALLOWED = new Set(["@bufbuild/protobuf", "@connectrpc/connect"]);

const OPTIONS = resolve(
  SRC,
  "../../../../contracts/variant-options/options.json",
);

const isOwnFile = (from: string, spec: string) =>
  spec.startsWith(".") &&
  (resolve(dirname(from), spec).startsWith(`${SRC}${sep}`) ||
    resolve(dirname(from), spec) === OPTIONS);

const files = readdirSync(SRC, { recursive: true, encoding: "utf8" })
  .filter((f) => f.endsWith(".ts") && !f.endsWith(".test.ts"))
  .map((f) => join(SRC, f));

describe("contract runs outside a browser, Next and Node", () => {
  it("holds hand-written and generated sources", () => {
    const names = files.map((f) => relative(SRC, f));
    expect(names).toContain(join("views", "orders.ts"));
    expect(names).toContain(
      join("generated", "platform", "order", "v1", "order_pb.ts"),
    );
  });

  it("imports only protobuf, connect, the option list and its own files", () => {
    const foreign = files.flatMap((f) =>
      importsOf(readFileSync(f, "utf8"), f)
        .filter(({ spec }) => !isOwnFile(f, spec) && !ALLOWED.has(spec))
        .map(({ spec }) => `${relative(SRC, f)}: ${spec}`),
    );
    expect(foreign).toEqual([]);
  });

  it("uses no Node or browser global", () => {
    const GLOBALS = /\b(?:process\.|Buffer\b|window\.|document\.|localStorage)/;
    const offenders = files
      .filter((f) => !f.includes(`${join(SRC, "generated")}`))
      .filter((f) => GLOBALS.test(readFileSync(f, "utf8")))
      .map((f) => relative(SRC, f));
    expect(offenders).toEqual([]);
  });
});

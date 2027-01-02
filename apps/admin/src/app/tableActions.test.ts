import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";

const SRC = resolve(__dirname, "..");

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

function unpinned(file: string): string[] {
  const tree = ts.createSourceFile(
    file,
    readFileSync(file, "utf8"),
    ts.ScriptTarget.Latest,
    true,
    ts.ScriptKind.TSX,
  );
  const found: string[] = [];
  const visit = (node: ts.Node) => {
    if (ts.isObjectLiteralExpression(node)) {
      const values = new Map(
        node.properties
          .filter(ts.isPropertyAssignment)
          .map((p) => [p.name.getText(), p.initializer.getText()]),
      );
      const key = values.get("key")?.replace(/ as const$/, "");
      if (
        values.get("title") === '"Thao tác"' &&
        key !== '"actions"' &&
        values.get("action") !== "true"
      )
        found.push(key ?? "");
    }
    ts.forEachChild(node, visit);
  };
  visit(tree);
  return found;
}

describe("table actions", () => {
  it("marks every action column so that it stays in view", () => {
    const loose = walk(SRC)
      .filter((p) => p.endsWith(".tsx") && !p.endsWith(".test.tsx"))
      .flatMap((p) => unpinned(p).map((key) => `${relative(SRC, p)}: ${key}`));
    expect(loose).toEqual([]);
  });
});

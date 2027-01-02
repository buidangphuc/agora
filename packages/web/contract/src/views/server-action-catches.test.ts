import { readFileSync, readdirSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";

const ROOT = resolve(__dirname, "../../../../..");
const APPS = ["buyer", "seller", "admin", "shipping"];
const CALLS_THE_SERVER = /Action$|^(?:call|send)$/;
const OWNED_ELSEWHERE = "apps/buyer/src/features/consent/ConsentBanner.tsx";

const sources = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name)
      ? [path]
      : [];
  });

const SERVER_ACTIONS = new Set(
  APPS.flatMap((app) => sources(join(ROOT, "apps", app, "src"))).flatMap(
    (path) => {
      const text = readFileSync(path, "utf8");
      if (!text.startsWith('"use server"')) return [];
      return [
        ...text.matchAll(/^export (?:async )?(?:function|const) (\w+)/gm),
      ].map((m) => m[1]);
    },
  ),
);

const callsTheServer = (node: ts.Node): boolean =>
  (ts.isCallExpression(node) &&
    ts.isIdentifier(node.expression) &&
    (CALLS_THE_SERVER.test(node.expression.text) ||
      SERVER_ACTIONS.has(node.expression.text))) ||
  (ts.forEachChild(node, callsTheServer) ?? false);

function swallowed(name: string, text: string): number[] {
  const file = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true);
  const lines: number[] = [];
  const visit = (node: ts.Node) => {
    let handler: ts.Node | undefined;
    if (
      ts.isTryStatement(node) &&
      node.catchClause &&
      callsTheServer(node.tryBlock)
    ) {
      handler = node.catchClause;
    } else if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      node.expression.name.text === "catch" &&
      callsTheServer(node.expression.expression)
    ) {
      handler = node.arguments[0];
    }
    if (handler && !handler.getText().includes("unstable_rethrow(")) {
      const { line } = file.getLineAndCharacterOfPosition(handler.getStart());
      lines.push(line + 1);
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return lines;
}

describe("a caught server action", () => {
  it("lets the control errors of Next pass", () => {
    const found = APPS.flatMap((app) =>
      sources(join(ROOT, "apps", app, "src")),
    ).flatMap((path) => {
      const text = readFileSync(path, "utf8");
      if (relative(ROOT, path) === OWNED_ELSEWHERE) return [];
      if (text.startsWith('"use server"')) return [];
      if (
        !text.startsWith('"use client"') &&
        !/from "[^"]*\/actions"/.test(text)
      )
        return [];
      return swallowed(path, text).map(
        (line) => `${relative(ROOT, path)}:${line}`,
      );
    });
    expect(found).toEqual([]);
  });

  it("is found in both forms of a catch", () => {
    const wrong = `
      async function a() { try { await saveAction(); } catch { fail(); } }
      const b = () => saveAction().catch(() => null);
    `;
    expect(swallowed("wrong.ts", wrong)).toEqual([2, 3]);
  });

  it("is found by the use server file, whatever the name", () => {
    const wrong = "const b = () => startSellerHandoff('/').catch(() => null);";
    expect(swallowed("wrong.ts", wrong)).toEqual([1]);
  });
});

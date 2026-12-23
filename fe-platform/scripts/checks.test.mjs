import { describe, expect, it } from "vitest";
import { scanImports } from "./check-boundaries.mjs";
import { scanDisables } from "./check-disables.mjs";
import { scanTokens } from "./check-tokens.mjs";
import { measure } from "./experiment-metrics.mjs";
import { publishEnv } from "./release-publish.mjs";

describe("scanImports", () => {
  it("flags a public route importing internal code", () => {
    const hits = scanImports(
      "templates/app/app/(public)/page.tsx",
      'import { x } from "../(internal)/dashboard/x";',
    );
    expect(hits.map((h) => h.rule)).toEqual(["public-imports-internal"]);
  });

  it("flags a package importing from an app", () => {
    const hits = scanImports(
      "packages/ui/src/a.ts",
      'import a from "@fe-platform/app/x";',
    );
    expect(hits.map((h) => h.rule)).toEqual(["package-imports-app"]);
  });

  it("flags an app importing generated code or the transport directly", () => {
    const text = [
      'import a from "@connectrpc/connect";',
      'import b from "@fe-platform/contract/src/generated/x";',
      'import c from "@bufbuild/protobuf";',
    ].join("\n");
    const hits = scanImports("templates/app/app/x.ts", text);
    expect(hits.map((h) => h.rule)).toEqual([
      "app-imports-transport",
      "app-imports-transport",
      "app-imports-transport",
    ]);
    expect(
      scanImports("packages/gateway-server/src/transport.ts", text),
    ).toEqual([]);
  });

  it("flags a client component importing server-only code", () => {
    const text = [
      '"use client";',
      'import { gatewayTransport } from "@fe-platform/gateway-server";',
      'import { getToken } from "../lib/session";',
    ].join("\n");
    const hits = scanImports("templates/app/app/x.tsx", text);
    expect(hits.map((h) => h.rule)).toEqual([
      "client-imports-server-only",
      "client-imports-server-only",
    ]);
    const server = text.replace('"use client";\n', "");
    expect(scanImports("templates/app/app/x.tsx", server)).toEqual([]);
  });

  it("allows ordinary imports", () => {
    expect(
      scanImports(
        "templates/app/app/(public)/page.tsx",
        'import { y } from "react";',
      ),
    ).toEqual([]);
  });
});

describe("scanDisables", () => {
  it("rejects ts-ignore and reasonless disables", () => {
    const text = [
      "// @ts-ignore",
      "// biome-ignore lint/a11y/useButtonType",
      "// eslint-disable-next-line",
    ].join("\n");
    const r = scanDisables(text);
    expect(r.count).toBe(3);
    expect(r.violations).toHaveLength(3);
  });

  it("accepts disables that state a reason", () => {
    const text = [
      "// biome-ignore lint/a11y/useButtonType: submit handled by parent form",
      "// @ts-expect-error upstream type is wrong",
      "// eslint-disable-next-line no-console -- debug hook",
    ].join("\n");
    const r = scanDisables(text);
    expect(r.count).toBe(3);
    expect(r.violations).toEqual([]);
  });

  it("counts nothing in clean code", () => {
    expect(scanDisables("const a = 1;")).toEqual({ count: 0, violations: [] });
  });
});

describe("scanTokens", () => {
  it("flags raw colours and arbitrary values", () => {
    const text = [
      'const a = "#fff";',
      'const b = "w-[13px]";',
      'const c = "rgb(0 0 0)";',
    ].join("\n");
    expect(scanTokens(text).map((v) => v.rule)).toEqual([
      "raw-colour-literal",
      "arbitrary-value",
      "raw-colour-function",
    ]);
  });

  it("allows a literal that states a reason", () => {
    const text = [
      "// tokens-allow: brand asset colour from vendor spec",
      'const a = "#fff";',
      'const b = "bg-[#000]"; // tokens-allow: third-party embed',
    ].join("\n");
    expect(scanTokens(text)).toEqual([]);
  });

  it("passes token-backed utilities", () => {
    expect(scanTokens('const a = "bg-surface-card p-4 rounded-lg";')).toEqual(
      [],
    );
  });
});

describe("measure", () => {
  it("counts button variants and spacing classes", () => {
    const m = measure(
      '<div className="p-4 gap-2 rounded-lg text-sm"><Button>Pay</Button><Button variant="ghost">Back</Button></div>',
    );
    expect(m.buttons).toEqual({
      total: 2,
      primary: 1,
      variants: ["ghost", "primary"],
    });
    expect(m.classes.spacing).toEqual(["gap-2", "p-4"]);
    expect(m.classes.radius).toEqual(["rounded-lg"]);
    expect(m.classes.text).toEqual(["text-sm"]);
  });
});

describe("publishEnv", () => {
  it("adds a dummy loopback token only when none is set", () => {
    const key = "npm_config_//127.0.0.1:4873/:_authToken";
    expect(publishEnv({})[key]).toBe("dev-local-anonymous");
    expect(publishEnv({ [key]: "mine" })[key]).toBe("mine");
  });
});

describe("scanImports layer rules", () => {
  it("flags a view importing loaders, session, the client or navigation", () => {
    const text = [
      'import { Card } from "@fe-platform/ui";',
      'import { guarded } from "../../lib/guard";',
      'import { gatewayTransport } from "@fe-platform/gateway-server";',
      'import { redirect } from "next/navigation";',
      'import { placeOrder } from "./actions";',
    ].join("\n");
    const hits = scanImports("templates/app/app/shop/CheckoutView.tsx", text);
    expect(hits.map((h) => [h.rule, h.spec])).toEqual([
      ["view-imports-data", "../../lib/guard"],
      ["view-imports-data", "@fe-platform/gateway-server"],
      ["view-imports-data", "next/navigation"],
      ["view-imports-data", "./actions"],
    ]);
  });

  it("allows presentation imports and type-only imports in a view", () => {
    const text = [
      'import { useState } from "react";',
      'import NextLink from "next/link";',
      'import { Card } from "@fe-platform/ui";',
      'import { components } from "@fe-platform/tokens";',
      'import { paymentOptions } from "../../domain/payment-methods";',
      'import { Page } from "../../components/Page";',
      'import { SummaryView } from "./SummaryView";',
      'import type { QuoteView } from "../../lib/checkout";',
      "import type {",
      "  Address,",
      '} from "@fe-platform/contract";',
    ].join("\n");
    expect(
      scanImports("templates/app/app/shop/CheckoutView.tsx", text),
    ).toEqual([]);
  });

  it("flags a domain file importing a framework, ui, loaders or server-only", () => {
    const text = [
      'import "server-only";',
      'import { useMemo } from "react";',
      'import { notFound } from "next/navigation";',
      'import { Button } from "@fe-platform/ui";',
      'import { getToken } from "../lib/session";',
      'import { Page } from "../components/Page";',
    ].join("\n");
    const hits = scanImports("templates/app/domain/orders.ts", text);
    expect(hits.map((h) => h.spec)).toEqual([
      "server-only",
      "react",
      "next/navigation",
      "@fe-platform/ui",
      "../lib/session",
      "../components/Page",
    ]);
    expect(new Set(hits.map((h) => h.rule))).toEqual(
      new Set(["domain-imports-framework"]),
    );
  });

  it("allows a domain file to import siblings, contract values and types", () => {
    const text = [
      'import { OrderStatus } from "@fe-platform/contract";',
      'import { formatMinor } from "./money";',
      'import type { ReactNode } from "react";',
    ].join("\n");
    expect(scanImports("templates/app/domain/orders.ts", text)).toEqual([]);
  });

  it("flags a forbidden directory import without a trailing slash", () => {
    const text = [
      'import { getToken } from "../lib";',
      'import { Page } from "../components";',
      'import { x } from "../app";',
    ].join("\n");
    expect(
      scanImports("templates/app/domain/orders.ts", text).map((h) => h.spec),
    ).toEqual(["../lib", "../components", "../app"]);
  });

  it("classifies type-only imports per declaration, not per line", () => {
    const sameLine =
      'import type { A } from "../lib/a"; import { load } from "../lib/guard";';
    expect(
      scanImports("templates/app/domain/orders.ts", sameLine).map(
        (h) => h.spec,
      ),
    ).toEqual(["../lib/guard"]);
    const inline = [
      'import { type ReactNode } from "react";',
      'import { type A, type B } from "../lib/types";',
      'export type { C } from "../lib/c";',
    ].join("\n");
    expect(scanImports("templates/app/domain/orders.ts", inline)).toEqual([]);
    const mixed = 'import { type ReactNode, useMemo } from "react";';
    expect(
      scanImports("templates/app/domain/orders.ts", mixed).map((h) => h.spec),
    ).toEqual(["react"]);
  });

  it("still flags an import whose clause holds a block or line comment", () => {
    const text = [
      'import { /* session helper */ getToken } from "../lib/session";',
      "import {",
      "  // loader",
      "  guarded,",
      '} from "../lib/guard";',
    ].join("\n");
    expect(
      scanImports("templates/app/domain/orders.ts", text).map((h) => [
        h.line,
        h.spec,
      ]),
    ).toEqual([
      [1, "../lib/session"],
      [5, "../lib/guard"],
    ]);
    const client = [
      '"use client";',
      'import { /* typed */ gatewayTransport } from "@fe-platform/gateway-server";',
    ].join("\n");
    expect(
      scanImports("templates/app/app/x.tsx", client).map((h) => h.rule),
    ).toEqual(["client-imports-server-only"]);
  });

  it("still sees an import that follows a regex literal containing a comment opener", () => {
    const text = [
      "const opener = /[/*]/;",
      'const load = () => import("../lib/guard");',
      "const tpl = `// not a comment ${'/*'}`;",
      'import { late } from "../lib/late";',
    ].join("\n");
    expect(
      scanImports("templates/app/domain/orders.ts", text).map((h) => [
        h.line,
        h.spec,
      ]),
    ).toEqual([
      [2, "../lib/guard"],
      [4, "../lib/late"],
    ]);
  });

  it("ignores imports that only appear inside comments and keeps URLs in strings", () => {
    const text = [
      '// import { x } from "../lib/guard";',
      "/*",
      ' import y from "react";',
      "*/",
      'const url = "https://example.com/a"; import { z } from "../lib/z";',
    ].join("\n");
    expect(
      scanImports("templates/app/domain/orders.ts", text).map((h) => [
        h.line,
        h.spec,
      ]),
    ).toEqual([[5, "../lib/z"]]);
  });

  it("exempts test files from the layer rules", () => {
    const text = 'import { render } from "@testing-library/react";';
    expect(
      scanImports("templates/app/app/shop/CheckoutView.test.tsx", text),
    ).toEqual([]);
    expect(
      scanImports(
        "templates/app/domain/views.test.ts",
        'import { vi } from "vitest";\nimport { x } from "../lib/guard";',
      ),
    ).toEqual([]);
  });
});

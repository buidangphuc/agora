import { spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { scanFile, scanImports, scanState, viewAllows } from "./index.mjs";

const view = "apps/buyer/src/features/order/OrderDetailView.tsx";

function specs(file, lines) {
  return scanImports(file, lines.join("\n")).map((h) => [h.rule, h.spec]);
}

describe("view rule on an app layout", () => {
  it("allows components of the same and other features, shared components and domain", () => {
    expect(
      specs(view, [
        'import { OrderStatusBadge } from "./OrderStatusBadge";',
        'import { Thumb } from "./parts/OrderItemThumb";',
        'import { ListingGrid } from "@/features/listing/ListingGrid";',
        'import { Button } from "@/components/ui/Button";',
        'import { orderSteps } from "./domain/lifecycle";',
        'import { mediaUrl } from "@/domain/media";',
        'import type { Order } from "@/generated/platform/order/v1/order_pb.js";',
      ]),
    ).toEqual([]);
  });

  it("flags actions, lib, generated code, data hooks and same-folder helpers", () => {
    expect(
      specs(view, [
        'import { cancelOrder } from "./actions";',
        'import { banUser } from "./userActions";',
        'import { logout } from "@/features/auth/actions";',
        'import { track } from "@/lib/analytics";',
        'import { guard } from "../../lib/guard";',
        'import { OrderStatus } from "@/generated/platform/order/v1/order_pb.js";',
        'import { usePending } from "@/features/order/usePending";',
        'import { orderSteps } from "./lifecycle";',
      ]).map(([rule, spec]) => `${rule} ${spec}`),
    ).toEqual(
      [
        "./actions",
        "./userActions",
        "@/features/auth/actions",
        "@/lib/analytics",
        "../../lib/guard",
        "@/generated/platform/order/v1/order_pb.js",
        "@/features/order/usePending",
        "./lifecycle",
      ].map((s) => `view-imports-data ${s}`),
    );
  });

  it("answers viewAllows for single specifiers", () => {
    expect(viewAllows("@fe-platform/ui")).toBe(true);
    expect(viewAllows("./KycRejectDialog")).toBe(true);
    expect(viewAllows("./kycActions")).toBe(false);
    expect(viewAllows("@/lib/usePending")).toBe(false);
  });
});

describe("import detection", () => {
  it("does not read a JSX attribute value as an import", () => {
    const text = [
      '<Field label="Từ ngày" name="from" type="date" value={params.from} />',
      '<Field name="import" kind="x" />',
    ].join("\n");
    expect(scanImports(view, text)).toEqual([]);
  });
});

describe("domain rule on the shared packages", () => {
  it.each([
    "@fe-platform/ui",
    "@fe-platform/session/return-url",
    "@fe-platform/analytics",
    "@fe-platform/analytics/consent",
  ])("flags %s", (spec) => {
    expect(
      scanImports(
        "src/features/cart/domain/x.ts",
        `import { x } from "${spec}";`,
      ),
    ).toEqual([{ line: 1, rule: "domain-imports-framework", spec }]);
  });

  it("allows the cursor stack, which holds no framework code", () => {
    const spec = "@fe-platform/ui/adapters/cursorStack";
    const scan = (from) =>
      scanImports(
        "src/features/cart/domain/x.ts",
        `import { x } from "${from}";`,
      );
    expect(scan(spec)).toEqual([]);
    expect(scan(`${spec}View`)).toHaveLength(1);
  });
});

describe("comments around imports", () => {
  const domain = "apps/buyer/src/features/order/domain/total.ts";

  it("still flags an import whose clause holds a block or line comment", () => {
    const text = [
      'import { /* session helper */ getToken } from "../../../lib/session";',
      "import {",
      "  // loader",
      "  guarded,",
      '} from "@/lib/guard";',
    ].join("\n");
    expect(scanImports(domain, text).map((h) => [h.line, h.spec])).toEqual([
      [1, "../../../lib/session"],
      [5, "@/lib/guard"],
    ]);
  });

  it("flags an annotated gateway-server import in a client component", () => {
    const text = [
      '"use client";',
      'import { /* typed */ gatewayTransport } from "@fe-platform/gateway-server";',
    ].join("\n");
    expect(
      scanImports("packages/web/template/app/x.tsx", text).map((h) => h.rule),
    ).toEqual(["client-imports-server-only"]);
  });

  it("keeps the guest guard out of client components, not the return URL", () => {
    const text = [
      '"use client";',
      'import { loginPath } from "@fe-platform/session/return-url";',
      'import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";',
    ].join("\n");
    expect(
      scanImports("src/features/x.tsx", text).map((h) => [h.line, h.rule]),
    ).toEqual([[3, "client-imports-server-only"]]);
  });

  it("does not let a stray apostrophe in JSX text hide a later import", () => {
    const text = [
      "const a = <p>Don't</p>;",
      'const load = () => import("../lib/guard");',
    ].join("\n");
    expect(
      scanImports(domain.replace(".ts", ".tsx"), text).map((h) => h.spec),
    ).toEqual(["../lib/guard"]);
  });

  it("still sees an import that follows a regex literal containing a comment opener", () => {
    const text = [
      "const opener = /[/*]/;",
      'const load = () => import("../lib/guard");',
      "const tpl = `// not a comment ${'/*'}`;",
      'import { late } from "@/lib/late";',
    ].join("\n");
    expect(scanImports(domain, text).map((h) => [h.line, h.spec])).toEqual([
      [2, "../lib/guard"],
      [4, "@/lib/late"],
    ]);
  });

  it("ignores imports that only appear inside comments and keeps URLs in strings", () => {
    const text = [
      '// import { x } from "@/lib/guard";',
      "/*",
      ' import y from "react";',
      "*/",
      'const url = "https://example.com/a"; import { z } from "../lib/z";',
    ].join("\n");
    expect(scanImports(domain, text).map((h) => [h.line, h.spec])).toEqual([
      [5, "../lib/z"],
    ]);
  });
});

describe("scanState", () => {
  it("flags boolean in-flight flags by name", () => {
    const text = [
      "const [pending, setPending] = useState(false);",
      "const [isLoading, setIsLoading] = useState<boolean>(true);",
      "const [uploading, setUploading] = useState<boolean>();",
    ].join("\n");
    expect(scanState("src/features/x/Form.tsx", text)).toEqual([
      { line: 1, rule: "async-boolean-state", spec: "pending" },
      { line: 2, rule: "async-boolean-state", spec: "isLoading" },
      { line: 3, rule: "async-boolean-state", spec: "uploading" },
    ]);
  });

  it("leaves visibility toggles, non-boolean state and test files alone", () => {
    const text = [
      "const [open, setOpen] = useState(false);",
      "const [collapsed, setCollapsed] = useState(true);",
      'const [status, setStatus] = useState("idle");',
      "const [loading, setLoading] = useState<Status>(initial);",
    ].join("\n");
    expect(scanState("src/features/x/Form.tsx", text)).toEqual([]);
    expect(
      scanState(
        "src/features/x/Form.test.tsx",
        "const [pending, setPending] = useState(false);",
      ),
    ).toEqual([]);
  });

  it("ignores useState text inside comments and strings", () => {
    const text = [
      "// const [loading, setLoading] = useState(false);",
      "/* const [pending, setPending] = useState(true); */",
      'const example = "const [saving, setSaving] = useState(false);";',
      "const doc = `const [busy, setBusy] = useState<boolean>(false);`;",
    ].join("\n");
    expect(scanState("src/features/x/Form.tsx", text)).toEqual([]);
  });

  it("sees React.useState and a declaration split over lines", () => {
    const text = [
      "const [",
      "  submitting,",
      "  setSubmitting,",
      "] = React.useState(false);",
    ].join("\n");
    expect(scanState("src/features/x/Form.tsx", text)).toEqual([
      { line: 2, rule: "async-boolean-state", spec: "submitting" },
    ]);
  });

  it("is part of scanFile, ordered by line", () => {
    const text = [
      'import { track } from "@/lib/analytics";',
      "const [saving, setSaving] = useState(false);",
    ].join("\n");
    expect(scanFile(view, text).map((h) => h.rule)).toEqual([
      "view-imports-data",
      "async-boolean-state",
    ]);
  });
});

describe("fe-checks binary", () => {
  const pkgDir = join(dirname(fileURLToPath(import.meta.url)), "..");
  const pkg = JSON.parse(readFileSync(join(pkgDir, "package.json"), "utf8"));
  const bin = join(pkgDir, pkg.bin["fe-checks"]);

  it("points at a file that exists and is tracked by git", () => {
    expect(existsSync(bin)).toBe(true);
    const ignored = spawnSync("git", ["check-ignore", "-q", bin], {
      cwd: pkgDir,
    });
    expect(ignored.status).toBe(1);
  });

  it("prints usage and exits 2 for an unknown command", () => {
    const run = spawnSync(process.execPath, [bin, "nope"], {
      encoding: "utf8",
    });
    expect(run.status).toBe(2);
    expect(run.stderr).toContain("usage: fe-checks boundaries");
  });
});

describe("platform-neutral contract package", () => {
  const file = "packages/web/contract/src/views/orders.ts";

  it.each([
    "react",
    "react-dom/client",
    "next/headers",
    "server-only",
    "node:net",
    "crypto",
    "fs/promises",
    "@connectrpc/connect-node",
    "@connectrpc/connect-web",
    "@fe-platform/session",
    "@fe-platform/gateway-server",
  ])("flags an import of %s, types included", (spec) => {
    const text = `import { a } from "${spec}";\nimport type { B } from "${spec}";`;
    expect(scanImports(file, text).map((h) => [h.rule, h.line])).toEqual([
      ["contract-imports-platform", 1],
      ["contract-imports-platform", 2],
    ]);
  });

  it("allows protobuf, connect and its own files", () => {
    const text = [
      'import { proto3 } from "@bufbuild/protobuf";',
      'import { Code } from "@connectrpc/connect";',
      'import { formatDate } from "../date-time";',
    ].join("\n");
    expect(scanImports(file, text)).toEqual([]);
  });

  it.each([
    "../../../gateway-server/src/index",
    "../../../session/src/server",
    "../../../template/lib/session",
    "../../..",
  ])("flags the relative import %s that leaves the package", (spec) => {
    const text = `import { a } from "${spec}";\nimport type { B } from "${spec}";`;
    for (const path of [file, `/repo/${file}`]) {
      expect(
        scanImports(path, text)
          .filter((h) => h.rule === "contract-imports-platform")
          .map((h) => h.line),
      ).toEqual([1, 2]);
    }
  });

  it("allows JSON data of the contract and no other file outside", () => {
    const spec = (path) => `import data from "${path}";`;
    const at = "packages/web/contract/src/variant-options.ts";
    expect(
      scanImports(
        at,
        spec("../../../../contracts/variant-options/options.json"),
      ),
    ).toEqual([]);
    for (const path of [
      "../../../../contracts/variant-options/options",
      "../../../../contexts/catalog/data.json",
      "../../../contracts/options.json",
      "../../../../contracts/../apps/x.json",
    ]) {
      expect(scanImports(at, spec(path))).toHaveLength(1);
    }
  });

  it("leaves its tests and the other packages alone", () => {
    const text = 'import { readFileSync } from "node:fs";';
    expect(
      scanImports("packages/web/contract/src/orders.test.ts", text),
    ).toEqual([]);
    expect(
      scanImports("packages/web/gateway-server/src/client-context.ts", text),
    ).toEqual([]);
  });
});

it("lets a view take the access sentences, and no other contract module", () => {
  expect(viewAllows("@fe-platform/contract/views/access")).toBe(true);
  expect(viewAllows("@fe-platform/contract/views/money")).toBe(false);
});

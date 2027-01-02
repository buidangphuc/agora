import { spawnSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { EXCEPTIONS, scanUi, scanUiTree, staleExceptions } from "./ui.mjs";
import { walk } from "./walk.mjs";

const rules = (text, file = "src/a.tsx") =>
  scanUi(text, file).map((v) => v.rule);

const WRONG = {
  "raw-palette": [
    '<p className="text-red-600" />',
    '<p className="hover:bg-primary-50" />',
    'const block = "animate-pulse bg-neutral-200";',
    '<div className="bg-gradient-to-r from-purple-600" />',
    '<p className="border-orange-200/80" />',
    'headerText: "text-white",',
    '<div className="border-s-red-500" />',
    '<div className="border-e-red-500" />',
    '<div className="inset-ring-red-500" />',
  ],
  "raw-control": [
    "<select\n  id={id}>",
    "<textarea />",
    "<textarea\n  rows={3}\n/>",
    '<input accept="image/*" />\n<textarea />\n{/* c */}',
  ],
  "browser-confirm": [
    'if (window.confirm("Xoá?")) remove();',
    "globalThis.confirm(text);",
    'if (!confirm("Xoá?")) return;',
    "confirm(message);",
    "if (!confirm(text)) return;",
    'self.confirm("x");',
  ],
  "hand-made-h1": ['<h1 className="text-2xl">Đơn</h1>', "<h1>{title}</h1>"],
  "second-money-formatter": [
    'new Intl.NumberFormat("vi-VN", { style: "currency" })',
    'n.toLocaleString("vi-VN", { currency: "VND" })',
    "<b>{price}đ</b>",
    "const text = `${total.toLocaleString()} ₫`;",
    "const xu = (n) => `${number.format(n)} xu`;",
    "function formatPrice(n) {",
    "const formatCurrency = (n) => n;",
    'n.toLocaleString("vi-VN") + "đ"',
    '{n.toLocaleString("vi-VN")} <span>đ</span>',
    '{n.toLocaleString("vi-VN")}\n  đ',
    '{n.toLocaleString("vi-VN")} đồng',
  ],
  "direct-next-link": [
    'import Link from "next/link";',
    "import NextLink from 'next/link';",
    'const Link = await import("next/link");',
  ],
  "other-spelling": [
    "<Button>Huỷ</Button>",
    "<Button>Xoá</Button>",
    'const t = "Mở khoá";',
    "<p>Hoà giải, tuỳ chọn</p>",
    'title="Đã huỷ"',
    "<b>HUỶ</b>",
    "<b>Huỷ</b>".normalize("NFD"),
  ],
};

const RIGHT = {
  "raw-palette": [
    '<p className="text-text-danger bg-surface-muted from-action-primary" />',
    '<p className="border-b-2 ring-2 z-50 gap-2 text-2xl" />',
  ],
  "raw-control": [
    "<Select label={x} />",
    "<Textarea />",
    "// A native <select> cannot sit beside a text input",
    "/* <textarea> */",
  ],
  "browser-confirm": [
    "async function confirm() {",
    "onConfirm={confirm}",
    "await dialog.confirm();",
    "function confirm(id) {}\nconfirm(id);",
    "const { confirm } = useDialog();\nconfirm(options);",
    "onClick={() => confirm()}",
  ],
  "hand-made-h1": [
    '<PageHeader app="buyer" title="Đơn" />',
    "<h2>{title}</h2>",
  ],
  "second-money-formatter": [
    "formatMoney(total)",
    'const n = new Intl.NumberFormat("vi-VN");',
    'currency: "VND",',
    "{count} đơn",
    'n.toLocaleString("vi-VN") + " đơn"',
    "{days} đánh giá",
    '<MoneyField suffix="đ" />',
    "<Step a={a}\n  xu={quote.xu} />",
  ],
  "direct-next-link": [
    'import { Link } from "@fe-platform/ui/adapters/Link";',
    'import { useRouter } from "next/navigation";',
  ],
  "other-spelling": [
    "<Button>Hủy</Button>",
    "<Button>Xóa</Button>",
    "<p>Hoàn tiền vào khoản thanh toán, thoát</p>",
    "<p>Quý này, quỹ, quỳ, quỷ, quỵt</p>",
    "<p>Hòa giải, tùy chọn, khóa, sức khỏe</p>",
  ],
};

describe("the ui rules", () => {
  it.each(
    Object.entries(WRONG).flatMap(([rule, all]) => all.map((s) => [rule, s])),
  )("%s refuses %s", (rule, sample) => {
    expect(rules(sample)).toContain(rule);
  });

  it.each(
    Object.entries(RIGHT).flatMap(([rule, all]) => all.map((s) => [rule, s])),
  )("%s allows %s", (rule, sample) => {
    expect(rules(sample)).not.toContain(rule);
  });

  it("names the line", () => {
    expect(scanUi("a\n<h1>", "src/a.tsx")).toEqual([
      { line: 2, rule: "hand-made-h1" },
    ]);
  });

  it("gives each exception a cause and drops the excepted rule only", () => {
    for (const e of EXCEPTIONS) expect(e.cause.length).toBeGreaterThan(20);
    const [first] = EXCEPTIONS;
    expect(
      scanUi("<h1>\n<textarea />", first.file).map((v) => v.rule),
    ).not.toContain(first.rule);
  });

  it("keeps no exception that nothing uses", () => {
    const root = resolve(__dirname, "../../../..");
    expect(
      staleExceptions(EXCEPTIONS, (file) =>
        readFileSync(join(root, file), "utf8"),
      ),
    ).toEqual([]);
  });

  it("finds an exception that nothing uses", () => {
    const list = [{ file: "apps/x/src/a.tsx", rule: "hand-made-h1" }];
    expect(staleExceptions(list, () => "<h1>")).toEqual([]);
    expect(staleExceptions(list, () => "<h2>")).toEqual(list);
    expect(
      staleExceptions(list, () => {
        throw new Error("gone");
      }),
    ).toEqual(list);
  });
});

describe("fe-checks ui", () => {
  const run = (text) => {
    const dir = mkdtempSync(join(tmpdir(), "fe-ui-"));
    mkdirSync(join(dir, "src", "test"), { recursive: true });
    writeFileSync(join(dir, "src", "a.tsx"), text);
    writeFileSync(join(dir, "src", "a.test.tsx"), "<textarea />");
    writeFileSync(join(dir, "src", "test", "b.tsx"), "<textarea />");
    const result = spawnSync(
      process.execPath,
      [resolve(__dirname, "cli.mjs"), "ui"],
      { cwd: dir, encoding: "utf8" },
    );
    rmSync(dir, { recursive: true });
    return result;
  };

  it("fails on a wrong file and passes on a right one", () => {
    const wrong = run("<textarea />");
    expect(wrong.status).toBe(1);
    expect(wrong.stdout).toContain("src/a.tsx:1  raw-control");
    expect(run("<Textarea />").status).toBe(0);
  });

  it("is part of the check of each app", () => {
    for (const app of ["buyer", "seller", "admin", "shipping"]) {
      const { scripts } = JSON.parse(
        readFileSync(
          resolve(__dirname, `../../../../apps/${app}/package.json`),
        ),
      );
      expect(scripts.check).toContain("fe-checks ui");
    }
  });

  it("the apps and the shared packages pass", () => {
    const root = resolve(__dirname, "../../../..");
    const found = [
      "apps/buyer",
      "apps/seller",
      "apps/admin",
      "apps/shipping",
    ].flatMap((app) => scanUiTree(join(root, app, "src"), root));
    expect(found).toEqual([]);
    const spelled = ["contract/src", "ui/src"]
      .flatMap((d) => [...walk(join(root, "packages/web", d))])
      .filter((f) => !/\.test\./.test(f))
      .filter((f) =>
        scanUi(readFileSync(f, "utf8"), f).some(
          (v) => v.rule === "other-spelling",
        ),
      );
    expect(spelled).toEqual([]);
  });
});

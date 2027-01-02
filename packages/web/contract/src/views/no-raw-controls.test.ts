import { readFileSync, readdirSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = resolve(__dirname, "../../../../..");
const APPS = ["buyer", "seller", "admin", "shipping"];
const RAW = /<(textarea|select)(\s|>|\/|$)/m;
const NOT_YET = [
  "apps/admin/src/features/admin/AuditLogView.tsx",
  "apps/admin/src/features/admin/CloseReportDialog.tsx",
  "apps/admin/src/features/vouchers/CreateVoucherForm.tsx",
  "apps/buyer/src/features/listing/ReportListingButton.tsx",
  "apps/buyer/src/features/order/ReturnRequestModal.tsx",
  "apps/seller/src/features/reviews/ReviewReplyForm.tsx",
];

const sources = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.tsx$/.test(entry.name) && !/\.test\.tsx$/.test(entry.name)
      ? [path]
      : [];
  });

const code = (text: string) =>
  text.replace(/\/\*[\s\S]*?\*\/|^\s*\/\/.*$/gm, "");

describe("a textarea or a select of an app", () => {
  it("is the shared component", () => {
    const found = APPS.flatMap((app) => sources(join(ROOT, "apps", app, "src")))
      .filter((path) => RAW.test(code(readFileSync(path, "utf8"))))
      .map((path) => relative(ROOT, path))
      .sort();
    expect(found).toEqual(NOT_YET);
  });

  it("is found in a wrong sample", () => {
    expect(RAW.test("<select\n  id={id}>")).toBe(true);
    expect(RAW.test("<textarea />")).toBe(true);
    expect(RAW.test("<Select label={x} />")).toBe(false);
  });
});

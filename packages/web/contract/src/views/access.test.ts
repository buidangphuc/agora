import { readFileSync, readdirSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

import * as access from "./access";

const ROOT = resolve(__dirname, "../../../../..");
const APPS = ["buyer", "seller", "admin", "shipping"];
const COPY =
  /"Không có quyền"|Bạn không có quyền thực hiện thao tác này\.|Tài khoản của bạn không có quyền xem trang này|Gateway từ chối quyền|Phiên đăng nhập (đã )?hết hạn|kết nối đến máy chủ|Không nhận được phiên đăng nhập|Tài khoản của bạn đã bị kh(óa|óa)|đầy đủ thông tin đăng nhập/;

const sources = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name)
      ? [path]
      : [];
  });

describe("permission, session and connection sentences", () => {
  it("are written in no app", () => {
    const found = APPS.flatMap((app) =>
      sources(join(ROOT, "apps", app, "src")),
    ).flatMap((path) =>
      readFileSync(path, "utf8")
        .split("\n")
        .flatMap((line, i) =>
          COPY.test(line) ? [`${relative(ROOT, path)}:${i + 1}`] : [],
        ),
    );
    expect(found).toEqual([]);
  });

  it("are all found by the check", () => {
    const missed = Object.values(access).filter(
      (text) => !COPY.test(`"${text}"`),
    );
    expect(missed).toEqual([]);
  });
});

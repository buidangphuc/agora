import { createHash } from "node:crypto";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import {
  PACKAGES,
  diffLockIntegrity,
  diffVendored,
  presentTargets,
  targets,
  write,
} from "./vendor.mjs";

const packed = new Map([
  ["a.tgz", Buffer.from("one")],
  ["b.tgz", Buffer.from("two")],
]);

function scratch() {
  return mkdtempSync(join(tmpdir(), "vendor-test-"));
}

describe("diffVendored", () => {
  it("accepts identical files", () => {
    const dir = scratch();
    try {
      write(packed, dir);
      expect(diffVendored(packed, dir)).toEqual([]);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("reports a missing and a different file", () => {
    const dir = scratch();
    try {
      writeFileSync(join(dir, "a.tgz"), "other");
      const problems = diffVendored(packed, dir);
      expect(problems).toHaveLength(2);
      expect(problems[0]).toContain("a.tgz: differs");
      expect(problems[1]).toContain("b.tgz: missing");
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});

describe("diffLockIntegrity", () => {
  const sha = (bytes) =>
    `sha512-${createHash("sha512").update(bytes).digest("base64")}`;
  const lock = (integrity) =>
    JSON.stringify({
      packages: {
        "node_modules/@fe-platform/a": {
          resolved: "file:vendor/a.tgz",
          integrity,
        },
        "node_modules/react": { resolved: "https://r/react.tgz" },
      },
    });

  it("accepts a lockfile whose integrity matches the tarball", () => {
    const app = scratch();
    try {
      writeFileSync(
        join(app, "package-lock.json"),
        lock(sha(Buffer.from("one"))),
      );
      expect(diffLockIntegrity(packed, app)).toEqual([]);
    } finally {
      rmSync(app, { recursive: true, force: true });
    }
  });

  it("reports a lockfile that still holds the previous integrity", () => {
    const app = scratch();
    try {
      writeFileSync(
        join(app, "package-lock.json"),
        lock(sha(Buffer.from("old"))),
      );
      const problems = diffLockIntegrity(packed, app);
      expect(problems).toHaveLength(1);
      expect(problems[0]).toContain("a.tgz: lockfile integrity is stale");
    } finally {
      rmSync(app, { recursive: true, force: true });
    }
  });

  it("skips an app without a lockfile", () => {
    const app = scratch();
    try {
      expect(diffLockIntegrity(packed, app)).toEqual([]);
    } finally {
      rmSync(app, { recursive: true, force: true });
    }
  });
});

describe("vendored packages", () => {
  it("lists the shared packages under stable names", () => {
    expect(PACKAGES.map((p) => p.file)).toEqual([
      "fe-platform-tokens.tgz",
      "fe-platform-ui.tgz",
      "fe-platform-api-client.tgz",
      "fe-platform-session.tgz",
      "fe-platform-checks.tgz",
    ]);
  });
});

describe("vendor targets", () => {
  it("declares the buyer, seller and admin apps", () => {
    expect(targets().map((t) => t.split("/").slice(-2).join("/"))).toEqual([
      "team-frontend/vendor",
      "team-frontend-seller/vendor",
      "team-frontend-admin/vendor",
    ]);
  });

  it("skips targets whose app directory does not exist", () => {
    const dir = scratch();
    try {
      mkdirSync(join(dir, "present"));
      const present = join(dir, "present", "vendor");
      const missing = join(dir, "missing", "vendor");
      expect(presentTargets([present, missing])).toEqual([present]);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});

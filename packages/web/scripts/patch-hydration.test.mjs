// @vitest-environment jsdom
import { spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import { join } from "node:path";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { repo, root } from "./lib.mjs";

const apps = ["apps/buyer", "apps/seller", "apps/admin", "apps/shipping"];

function lazyChild(element) {
  let value;
  const pending = {
    status: "pending",
    then: (resolve) => {
      value = element;
      pending.status = "fulfilled";
      resolve(element);
    },
  };
  return {
    $$typeof: Symbol.for("react.lazy"),
    _payload: null,
    _init: () => {
      if (value) return value;
      queueMicrotask(() => pending.then(() => {}));
      throw pending;
    },
  };
}

beforeAll(() => {
  for (const app of apps)
    expect(
      spawnSync("node", [join(root, "scripts/patch-next.mjs")], {
        cwd: join(repo, app),
      }).status,
    ).toBe(0);
});

describe("hydration with the react-dom of next", () => {
  it.each(apps)(
    "%s keeps the server DOM when the child of an element arrives late",
    async (app) => {
      const require = createRequire(join(repo, app, "package.json"));
      const React = require("next/dist/compiled/react");
      const { hydrateRoot } = require("next/dist/compiled/react-dom/client");
      const container = document.createElement("div");
      container.innerHTML = "<main><p>late</p></main>";
      const server = container.querySelector("p");
      const errors = [];

      React.startTransition(() => {
        hydrateRoot(
          container,
          React.createElement(
            "main",
            null,
            lazyChild(React.createElement("p", null, "late")),
          ),
          { onRecoverableError: (error) => errors.push(error.message) },
        );
      });
      await vi.waitFor(() =>
        expect(
          Object.keys(container.querySelector("p")).some((k) =>
            k.startsWith("__reactFiber"),
          ),
        ).toBe(true),
      );

      expect(errors).toEqual([]);
      expect(container.querySelector("p")).toBe(server);
    },
  );
});

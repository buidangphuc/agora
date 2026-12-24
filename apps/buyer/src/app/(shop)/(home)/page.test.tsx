import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Writable } from "node:stream";
import { renderToPipeableStream } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

// Async server components cannot render in the plain React DOM server, so the
// slow block is modelled the way Suspense sees it: it suspends until released.
const gate = vi.hoisted(() => {
  let release: () => void = () => {};
  let released = false;
  const promise = new Promise<void>((r) => {
    release = () => {
      released = true;
      r();
    };
  });
  return { promise, release: () => release(), isReleased: () => released };
});

vi.mock("next/headers", () => ({
  cookies: () => {
    throw new Error("metadata must not read cookies");
  },
  headers: () => {
    throw new Error("metadata must not read request headers");
  },
}));
vi.mock("@/features/home/FeedBlock", () => ({
  FeedBlock: () => {
    if (!gate.isReleased()) throw gate.promise;
    return <p>FEED_CONTENT</p>;
  },
}));
vi.mock("@/features/home/CategoryGridBlock", () => ({
  CategoryGridBlock: () => <p>CATEGORY_CONTENT</p>,
}));
const welcome = vi.hoisted(() => {
  let release: () => void = () => {};
  let released = true;
  const promise = new Promise<void>((r) => {
    release = () => {
      released = true;
      r();
    };
  });
  return {
    promise,
    hold: () => {
      released = false;
    },
    release: () => release(),
    isReleased: () => released,
  };
});

vi.mock("@/features/welcome/WelcomePanel", () => ({
  WelcomePanel: () => {
    if (!welcome.isReleased()) throw welcome.promise;
    return <p>WELCOME_PANEL</p>;
  },
}));
vi.mock("@/features/home/FlashSaleBlock", () => ({
  FlashSaleBlock: () => <p>FLASH_SALE</p>,
}));
vi.mock("@/features/home/LoyaltyBlock", () => ({
  LoyaltyBlock: () => null,
}));
vi.mock("@/features/home/AssistantBlock", () => ({
  AssistantBlock: () => null,
}));
vi.mock("@/features/home/RecentlyViewedRow", () => ({
  RecentlyViewedRow: () => <p>RECENTLY_VIEWED</p>,
}));
vi.mock("@/features/recommendations/RecommendationsRow", () => ({
  RecommendationsRow: () => <p>PERSONAL_ROW</p>,
}));

import HomePage, { generateMetadata } from "./page";

function collect(): { sink: Writable; text: () => string } {
  let out = "";
  const sink = new Writable({
    write(chunk, _enc, cb) {
      out += chunk.toString();
      cb();
    },
  });
  return { sink, text: () => out };
}

describe("HomePage streaming", () => {
  it("shows hero, hubs and categories while a slow feed shows its skeleton", async () => {
    const { sink, text } = collect();
    let shell = "";
    const done = new Promise<void>((resolve) => {
      const stream = renderToPipeableStream(<HomePage />, {
        onShellReady() {
          stream.pipe(sink);
        },
        onAllReady() {
          resolve();
        },
      });
      setTimeout(() => {
        shell = text();
        gate.release();
      }, 50);
    });

    await done;
    // Shell flushed before the feed resolved.
    expect(shell).toContain("Mua ngay");
    expect(shell).toContain("Kho voucher");
    expect(shell).toContain("CATEGORY_CONTENT");
    expect(shell).not.toContain("FEED_CONTENT");
    expect(shell).toContain('aria-busy="true"');
    // Everything arrives once the feed resolves.
    expect(text()).toContain("FEED_CONTENT");
  });

  it("W9 mounts the WelcomePanel above the hero", async () => {
    const { sink, text } = collect();
    await new Promise<void>((resolve) => {
      const stream = renderToPipeableStream(<HomePage />, {
        onShellReady() {
          stream.pipe(sink);
        },
        onAllReady() {
          resolve();
        },
      });
      setTimeout(() => gate.release(), 0);
    });
    const html = text();
    expect(html).toContain("WELCOME_PANEL");
    expect(html.indexOf("WELCOME_PANEL")).toBeLessThan(
      html.indexOf("Mua ngay"),
    );
  });

  it("W10 a slow WelcomePanel never delays the hero and renders nothing as fallback", async () => {
    welcome.hold();
    const { sink, text } = collect();
    let shell = "";
    await new Promise<void>((resolve) => {
      const stream = renderToPipeableStream(<HomePage />, {
        onShellReady() {
          stream.pipe(sink);
        },
        onAllReady() {
          resolve();
        },
      });
      setTimeout(() => {
        shell = text();
        gate.release();
        welcome.release();
      }, 50);
    });
    expect(shell).toContain("Mua ngay");
    expect(shell).not.toContain("WELCOME_PANEL");
    expect(text()).toContain("WELCOME_PANEL");
  });
});

describe("HomePage order", () => {
  it("puts the personal row directly after the flash sale and before the feed", async () => {
    gate.release();
    const { sink, text } = collect();
    await new Promise<void>((resolve) => {
      const stream = renderToPipeableStream(<HomePage />, {
        onAllReady() {
          stream.pipe(sink);
          resolve();
        },
      });
    });
    const blocks = text().match(
      /CATEGORY_CONTENT|FLASH_SALE|PERSONAL_ROW|FEED_CONTENT|RECENTLY_VIEWED/g,
    );
    expect(blocks).toEqual([
      "CATEGORY_CONTENT",
      "FLASH_SALE",
      "PERSONAL_ROW",
      "FEED_CONTENT",
      "RECENTLY_VIEWED",
    ]);
  });
});

describe("HomePage metadata", () => {
  it("uses the default title, a Vietnamese description and the site root as canonical", () => {
    const md = generateMetadata();
    expect(md.title).toEqual({ absolute: "Agora | Sàn thương mại điện tử" });
    expect(md.description).toContain("sàn thương mại điện tử");
    expect(md.alternates?.canonical).toBe("http://localhost:3000/");
  });

  it("takes canonical and og:url from the site config, never from the request Host", () => {
    const md = generateMetadata();
    expect(md.alternates?.canonical).toBe("http://localhost:3000/");
    expect(md.openGraph?.url).toBe("http://localhost:3000/");
  });

  it("ships the icon file that Next links as the favicon", () => {
    const icon = readFileSync(join(__dirname, "../../icon.svg"), "utf8");
    expect(icon.trimStart()).toMatch(/^(<\?xml[^>]*>\s*)?<svg[\s>]/);
  });
});

import { relative } from "node:path";
import { read, walk } from "./walk.mjs";

const HUES =
  "primary|neutral|slate|gray|zinc|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose";
const PAINTS =
  "bg|text|border(?:-[trblxy])?|ring(?:-offset)?|from|via|to|fill|stroke|outline|divide|decoration|placeholder|accent|caret|shadow";

const RULES = {
  "raw-palette": new RegExp(
    String.raw`(?<![\w-])(?:${PAINTS})-(?:(?:${HUES})-\d{2,3}|white|black)(?![\w-])`,
  ),
  "raw-control": /<(?:textarea|select)(?![\w-])/,
  "browser-confirm":
    /\b(?:window|globalThis)\??\.confirm\b|(?<![\w.])confirm\(\s*["'`]/,
  "hand-made-h1": /<h1(?![\w-])/,
  "second-money-formatter":
    /style:\s*["']currency["']|toLocaleString\([^)]*currency:|\}\s*(?:đ|₫|VND|xu)(?!\p{L})|\b(?:function|const)\s+format(?:Money|Price|Currency|Vnd|VND|Xu|Dong)\b/u,
  "direct-next-link": /from\s+["']next\/link["']/,
  "other-spelling": /Huỷ|huỷ/,
};

export const EXCEPTIONS = [
  {
    file: "apps/buyer/src/app/(shop)/listing/[id]/page.tsx",
    rule: "hand-made-h1",
    cause:
      "the product name sits in the card beside the price, not at the top of the page",
  },
  {
    file: "apps/buyer/src/app/(shop)/shop/[id]/page.tsx",
    rule: "hand-made-h1",
    cause:
      "the name of a closed shop stands alone above its notice, in the small size",
  },
  {
    file: "apps/buyer/src/features/shop/ShopHeaderCard.tsx",
    rule: "hand-made-h1",
    cause:
      "the shop name sits in the shop card beside the avatar and is cut to one line",
  },
  {
    file: "apps/buyer/src/features/home/Hero.tsx",
    rule: "hand-made-h1",
    cause: "the headline of the home banner, on a gradient with its own size",
  },
  {
    file: "apps/buyer/src/features/voucher/VouchersView.tsx",
    rule: "hand-made-h1",
    cause:
      "the headline of the voucher banner, on a gradient with its own size",
  },
  {
    file: "apps/buyer/src/features/assistant/AssistantChatView.tsx",
    rule: "hand-made-h1",
    cause:
      "the headline of the assistant banner, on a gradient with its own size",
  },
  {
    file: "apps/buyer/src/features/chat/ChatView.tsx",
    rule: "hand-made-h1",
    cause:
      "the title of the thread list in a full height chat, in the small size",
  },
  {
    file: "apps/buyer/src/features/order/OrderDetailView.tsx",
    rule: "hand-made-h1",
    cause:
      "the title row holds the state tag, which must not be part of the heading name",
  },
  {
    file: "apps/buyer/src/features/auth/AuthPanel.tsx",
    rule: "hand-made-h1",
    cause:
      "the centred title of a sign in card, which PageHeader does not draw",
  },
  {
    file: "apps/seller/src/app/(auth)/login/page.tsx",
    rule: "hand-made-h1",
    cause:
      "the centred title of a sign in card, which PageHeader does not draw",
  },
];

const blank = (match) => match.replace(/[^\n]/g, " ");
const withoutComments = (text) =>
  text.replace(/\/\*[\s\S]*?\*\/|^[ \t]*\/\/.*$/gm, blank);

const violations = (text) =>
  withoutComments(text)
    .split("\n")
    .flatMap((line, i) =>
      Object.entries(RULES)
        .filter(([, re]) => re.test(line))
        .map(([rule]) => ({ line: i + 1, rule })),
    );

export function scanUi(text, file) {
  const allowed = new Set(
    EXCEPTIONS.filter((e) => e.file.endsWith(file)).map((e) => e.rule),
  );
  return violations(text).filter((v) => !allowed.has(v.rule));
}

const NOT_SCREENS = /(?:^|\/)(?:test|__tests__|gen)\/|\.(?:test|spec)\./;

export function scanUiTree(srcDir, root) {
  return [...walk(srcDir)].flatMap((path) => {
    if (NOT_SCREENS.test(relative(srcDir, path))) return [];
    const file = relative(root, path).replaceAll("\\", "/");
    const repoPath = path.replaceAll("\\", "/");
    const excepted = EXCEPTIONS.filter((e) =>
      repoPath.endsWith(`/${e.file}`),
    ).map((e) => e.rule);
    return violations(read(path))
      .filter((v) => !excepted.includes(v.rule))
      .map((v) => ({ file, ...v }));
  });
}

export function staleExceptions(list, textOf) {
  return list.filter((e) => {
    try {
      return !violations(textOf(e.file)).some((v) => v.rule === e.rule);
    } catch {
      return true;
    }
  });
}

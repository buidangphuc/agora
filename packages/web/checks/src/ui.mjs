import { relative } from "node:path";
import ts from "typescript";
import { read, walk } from "./walk.mjs";

const HUES =
  "primary|neutral|slate|gray|zinc|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose";
const PAINTS =
  "bg|text|border(?:-[trblxyse])?|(?:inset-)?ring(?:-offset)?|from|via|to|fill|stroke|outline|divide|decoration|placeholder|accent|caret|shadow";

const UNIT = String.raw`(?:đồng|đ|₫|VNĐ|VND|xu(?![\w$]|\s*[=:(\[]|\.\w))(?!\p{L})`;
const FORMATTED = String.raw`(?:toLocaleString|\.format)\((?:[^()]|\([^()]*\))*\)`;
const BETWEEN = String.raw`(?:[\s+"'${"`"}{}()]|\$\{|<\/?[A-Za-z]?[^<>]*>)*`;

const RULES = {
  "raw-palette": [
    new RegExp(
      String.raw`(?<![\w-])(?:${PAINTS})-(?:(?:${HUES})-\d{2,3}|white|black)(?![\w-])`,
    ),
  ],
  "raw-control": [/<(?:textarea|select)(?![\w-])/],
  "browser-confirm": [
    /\b(?:window|globalThis|self)\??\.confirm\b|(?<![\w.])confirm\(\s*["'`]/,
  ],
  "hand-made-h1": [/<h1(?![\w-])/],
  "second-money-formatter": [
    /style:\s*["']currency["']|toLocaleString\([^)]*currency:|\b(?:function|const)\s+format(?:Money|Price|Currency|Vnd|VND|Xu|Dong)\b/,
    new RegExp(String.raw`\}\s*${UNIT}`, "u"),
    new RegExp(`${FORMATTED}${BETWEEN}${UNIT}`, "u"),
  ],
  "direct-next-link": [/(?:from\s+|import\(\s*)["']next\/link["']/],
  "other-spelling": [/o[áàảãạéèẻẽẹ](?!\p{L})|(?<!q)u[ýỳỷỹỵ](?!\p{L})/iu],
};

const BARE_CONFIRM = /(?<![\w.$])confirm\((?!\s*\))/;
const OWN_CONFIRM =
  /\b(?:function|const|let|var)\s+confirm\b|[{,]\s*confirm\s*(?=[,}=:])|\bimport\b[^;]*\bconfirm\b/;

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
      "the state tag sits beside the title in the left column of the order card, and PageHeader puts its actions at the far end of a header of its own",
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

function commentRanges(text, file) {
  const kind = /\.[cm]?[jt]sx$/.test(file)
    ? ts.ScriptKind.TSX
    : ts.ScriptKind.TS;
  const source = ts.createSourceFile(
    file,
    text,
    ts.ScriptTarget.Latest,
    true,
    kind,
  );
  const ranges = [];
  const visit = (node) => {
    const children = node.getChildren(source);
    if (children.length > 0) return children.forEach(visit);
    if (node.kind === ts.SyntaxKind.JsxText) return;
    ranges.push(
      ...(ts.getLeadingCommentRanges(text, node.pos) ?? []),
      ...(ts.getTrailingCommentRanges(text, node.pos) ?? []),
    );
  };
  visit(source);
  return ranges;
}

function withoutComments(text, file) {
  const chars = text.split("");
  for (const { pos, end } of commentRanges(text, file)) {
    for (let i = pos; i < end; i++) if (chars[i] !== "\n") chars[i] = " ";
  }
  return chars.join("");
}

function violations(text, file) {
  const code = withoutComments(text.normalize("NFC"), file);
  const rules = Object.entries(RULES);
  if (!OWN_CONFIRM.test(code)) {
    rules.push(["browser-confirm", [BARE_CONFIRM]]);
  }
  const found = new Map();
  for (const [rule, patterns] of rules) {
    for (const re of patterns) {
      for (const match of code.matchAll(new RegExp(re, `${re.flags}g`))) {
        const line = code.slice(0, match.index).split("\n").length;
        found.set(`${line} ${rule}`, { line, rule });
      }
    }
  }
  return [...found.values()].sort((a, b) => a.line - b.line);
}

export function scanUi(text, file) {
  const allowed = new Set(
    EXCEPTIONS.filter((e) => e.file.endsWith(file)).map((e) => e.rule),
  );
  return violations(text, file).filter((v) => !allowed.has(v.rule));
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
    return violations(read(path), file)
      .filter((v) => !excepted.includes(v.rule))
      .map((v) => ({ file, ...v }));
  });
}

export function staleExceptions(list, textOf) {
  return list.filter((e) => {
    try {
      return !violations(textOf(e.file), e.file).some((v) => v.rule === e.rule);
    } catch {
      return true;
    }
  });
}

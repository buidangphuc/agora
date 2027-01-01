import { readFileSync, readdirSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = resolve(__dirname, "../../../../..");
const APPS = ["buyer", "seller", "admin"];

const RULES: Record<string, RegExp> = {
  "reads a money or booking state":
    /\bUndo(?:Money|Booking)State\b|\b(?:money|booking)State\b/,
  "decides by the status of a return":
    /(?:[=!]==?|\bcase)\s*ReturnStatus\.|\bReturnStatus\.\w+\s*[=!]==?|\.includes\(\s*ReturnStatus\./,
  "writes money of a refund by hand":
    /\b(?:formatPrice|formatCurrency)\(\s*(?:undo|quote)\w*\.|\b(?:undo|quote)\w*\.(?:money|xu|asked|platformVoucher|sellerNet)\b[^\n]*(?:toLocaleString|Intl\.NumberFormat|₫|đ`)/,
};

const LEFT = String.raw`(?:goodsLeft|shippingLeft|claimLimit)\b`;
const OPERATOR = String.raw`(?:\+=?|(?<!-)-(?!-)=?|[!=]==?|<=?|(?<!=)>=?)`;
const BEFORE_NAME = String.raw`(?:(?:Number|Math\.\w+)?\(\s*)*(?:\w+[?!]?\.)*`;
const AFTER_NAME = String.raw`(?:\s*\?\?\s*\d+)?(?:\s*\))*`;

RULES["reads where the returned goods are for the stock"] =
  /\bstockState\b|\bUndoStockState\b/;
RULES["adds or compares what is left of an order"] = new RegExp(
  String.raw`\b${LEFT}${AFTER_NAME}\s*${OPERATOR}|${OPERATOR}\s*${BEFORE_NAME}${LEFT}`,
);

const OF_BUYER_OR_SELLER = /^apps\/(?:buyer|seller)\//;
const STATUS_OF_A_DISPUTE =
  /(?:[=!]==?|\bcase)\s*(?:DisputeStatus\.|"(?:OPEN|INVESTIGATING)")/;

const PRICE_OF_UNITS = new RegExp(
  String.raw`\bunitPrice\b${AFTER_NAME}\s*\*|\*=?\s*${BEFORE_NAME}unitPrice\b`,
);
const OF_A_RETURN = /(?:return|undo|goodsback)[^/]*$/i;

const sources = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name)
      ? [path]
      : [];
  });

const rulesOf = (file: string): Record<string, RegExp> => ({
  ...RULES,
  ...(OF_BUYER_OR_SELLER.test(relative(ROOT, file))
    ? { "decides by the status of a dispute": STATUS_OF_A_DISPUTE }
    : {}),
  ...(OF_A_RETURN.test(file)
    ? { "prices returned units by hand": PRICE_OF_UNITS }
    : {}),
});

describe("no own rules", () => {
  it("the apps hold no rule about undos", () => {
    const files = APPS.map((app) => sources(join(ROOT, "apps", app, "src")));
    for (const ofApp of files) expect(ofApp.length).toBeGreaterThan(50);

    const found = files.flat().flatMap((file) =>
      readFileSync(file, "utf8")
        .split("\n")
        .flatMap((line, i) =>
          Object.entries(rulesOf(file))
            .filter(([, rule]) => rule.test(line))
            .map(([name]) => `${relative(ROOT, file)}:${i + 1} ${name}`),
        ),
    );

    expect(found).toEqual([]);
  });

  it.each([
    "q.goodsLeft + q.shippingLeft",
    "typed > left.claimLimit",
    "typed > (left?.claimLimit ?? 0)",
    "(left?.goodsLeft ?? 0) + (left?.shippingLeft ?? 0)",
    "typed > Number(res.claimLimit)",
    "Number(res.claimLimit) < typed",
    "sum += q.goodsLeft",
    "rest -= left.shippingLeft",
  ])("refuses %s", (line) => {
    expect(line).toMatch(RULES["adds or compares what is left of an order"]);
  });

  it.each([
    "const limit = left ? left.claimLimit : null;",
    "amountAsk(typed, left?.claimLimit ?? null)",
    "shippingLeft: Number(res.shippingLeft),",
    "<Row limit={q.claimLimit} />",
    "const ask = () => q.goodsLeft;",
  ])("allows %s", (line) => {
    expect(line).not.toMatch(
      RULES["adds or compares what is left of an order"],
    );
  });

  it.each([
    "l.unitPrice * n",
    "Number(l.unitPrice) * n",
    "n * Number(l.unitPrice)",
    "(l.unitPrice ?? 0) * n",
    "sum *= l.unitPrice",
  ])("refuses the price %s", (line) => {
    expect(line).toMatch(PRICE_OF_UNITS);
  });

  it.each(["formatMoney(l.unitPrice)", "unitPrice: Number(l.unitPrice),"])(
    "allows the price %s",
    (line) => {
      expect(line).not.toMatch(PRICE_OF_UNITS);
    },
  );
});

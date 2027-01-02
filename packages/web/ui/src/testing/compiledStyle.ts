import appConfig from "@fe-platform/config/tailwind";
import postcss, { type Rule } from "postcss";
import tailwind from "tailwindcss";

export interface Declaration {
  value: string;
  selector: string;
}

export interface CompiledStyle {
  get(property: string): string | undefined;
  all(property: string): Declaration[];
}

const HOVER = /(?<!\\):hover/g;

function specificity(selector: string): number {
  return selector.match(/(?<!\\)(\.|\[|:(?!:))/g)?.length ?? 0;
}

export async function compiledStyle(
  element: Element,
  { hover = false }: { hover?: boolean } = {},
): Promise<CompiledStyle> {
  const { root } = await postcss([
    tailwind({
      ...appConfig,
      content: [
        { raw: element.getAttribute("class") ?? "", extension: "html" },
      ],
      corePlugins: { preflight: false },
    }),
  ]).process("@tailwind utilities;", { from: undefined });

  const matched: { rule: Rule; selector: string; weight: number }[] = [];
  root.walkRules((rule) => {
    if (rule.parent?.type !== "root") return;
    for (const selector of rule.selectors) {
      const probe = hover ? selector.replace(HOVER, "") : selector;
      if (!hover && probe.match(HOVER)) continue;
      if (probe.includes("::") || !element.matches(probe)) continue;
      matched.push({ rule, selector, weight: specificity(selector) });
    }
  });
  matched.sort((a, b) => a.weight - b.weight);

  const all = (property: string) =>
    matched.flatMap(({ rule, selector }) =>
      rule.nodes.flatMap((node) =>
        node.type === "decl" && node.prop === property
          ? [{ value: node.value, selector }]
          : [],
      ),
    );
  return { all, get: (property) => all(property).at(-1)?.value };
}

import axe from "axe-core";

const OFF_BY_DEFAULT = ["color-contrast", "heading-order", "region"];

export async function violations(
  node: Element,
  enabledRules: string[] = [],
): Promise<string[]> {
  const result = await axe.run(node, {
    rules: Object.fromEntries(
      OFF_BY_DEFAULT.map((id) => [id, { enabled: enabledRules.includes(id) }]),
    ),
  });
  return result.violations.flatMap((v) =>
    v.nodes.map((n) => `${v.id}: ${n.html}`),
  );
}

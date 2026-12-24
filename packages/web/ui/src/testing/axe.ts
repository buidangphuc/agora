import axe from "axe-core";

export async function violations(node: Element): Promise<string[]> {
  const result = await axe.run(node, {
    rules: {
      "color-contrast": { enabled: false },
      "heading-order": { enabled: false },
      region: { enabled: false },
    },
  });
  return result.violations.flatMap((v) =>
    v.nodes.map((n) => `${v.id}: ${n.html}`),
  );
}

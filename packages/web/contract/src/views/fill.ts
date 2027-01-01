const PLACEHOLDER = /\{(\w+)\}/g;

export function fill(
  template: string,
  values: Record<string, string | undefined>,
): { text: string; missing: boolean } {
  let missing = false;
  const text = template.replace(PLACEHOLDER, (_, name: string) => {
    const value = Object.hasOwn(values, name) ? values[name] : undefined;
    missing ||= value === undefined;
    return value ?? "";
  });
  return { text, missing };
}

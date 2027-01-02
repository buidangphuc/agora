export interface EngineerTools {
  jaeger?: string;
  kafkaUi?: string;
  grafana?: string;
}

const VARIABLES = {
  jaeger: "JAEGER_UI_URL",
  kafkaUi: "KAFKA_UI_URL",
  grafana: "GRAFANA_URL",
} as const;

export function engineerTools(
  env: Record<string, string | undefined>,
): EngineerTools {
  const tools: EngineerTools = {};
  for (const [tool, variable] of Object.entries(VARIABLES)) {
    const address = (env[variable] ?? "").trim().replace(/\/+$/, "");
    if (/^https?:\/\//.test(address)) {
      tools[tool as keyof EngineerTools] = address;
    }
  }
  return tools;
}

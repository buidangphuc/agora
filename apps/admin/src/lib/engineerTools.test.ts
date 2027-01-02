import { describe, expect, it } from "vitest";

import { engineerTools } from "./engineerTools";

describe("engineer tools", () => {
  it("offers no tool without an address", () => {
    expect(engineerTools({})).toEqual({});
    expect(engineerTools({ GRAFANA_URL: "  " })).toEqual({});
  });

  it("takes each configured address without its last slash", () => {
    expect(
      engineerTools({
        JAEGER_UI_URL: "https://jaeger.example/",
        KAFKA_UI_URL: "http://localhost:8088",
        GRAFANA_URL: "https://grafana.example/d",
      }),
    ).toEqual({
      jaeger: "https://jaeger.example",
      kafkaUi: "http://localhost:8088",
      grafana: "https://grafana.example/d",
    });
  });

  it("refuses an address that is not http or https", () => {
    expect(engineerTools({ GRAFANA_URL: "javascript:alert(1)" })).toEqual({});
  });
});

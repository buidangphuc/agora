import { describe, expect, it } from "vitest";

import { loadGatewayConfig } from "./config";

describe("loadGatewayConfig", () => {
  it("defaults to the local gateway", () => {
    expect(loadGatewayConfig({}).gatewayUrl).toBe("http://127.0.0.1:8080");
  });
  it("accepts an http(s) override", () => {
    expect(
      loadGatewayConfig({ GATEWAY_URL: "https://gw.example" }).gatewayUrl,
    ).toBe("https://gw.example");
  });
  it("rejects a non-http URL", () => {
    expect(() => loadGatewayConfig({ GATEWAY_URL: "ftp://x" })).toThrow(
      /GATEWAY_URL/,
    );
    expect(() => loadGatewayConfig({ GATEWAY_URL: "nope" })).toThrow(
      /GATEWAY_URL/,
    );
  });
});

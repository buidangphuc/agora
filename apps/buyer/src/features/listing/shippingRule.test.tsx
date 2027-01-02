import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { calculateShippingFee } from "@/lib/gateway/orders";
import { ShippingInfo } from "./ShippingInfo";

vi.mock("@/lib/gateway/addresses", () => ({ listAddresses: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({ calculateShippingFee: vi.fn() }));

describe("shipping amounts come from order", () => {
  it("shows the range and threshold of the quote", async () => {
    vi.mocked(calculateShippingFee).mockResolvedValue({
      shippingFee: 21000,
      isFreeShipping: false,
      estimatedDeliveryAt: null,
      minFee: 11000,
      maxFee: 44000,
      freeShippingFrom: 777000,
    });
    const { container } = render(
      await ShippingInfo({ signedIn: false, shipFromProvince: 1 }),
    );
    expect(container).toHaveTextContent("11.000");
    expect(container).toHaveTextContent("44.000");
    expect(container).toHaveTextContent("777.000");
  });

  it("names no amount without a quote", async () => {
    vi.mocked(calculateShippingFee).mockResolvedValue(null);
    const { container } = render(
      await ShippingInfo({ signedIn: false, shipFromProvince: 1 }),
    );
    expect(container).not.toHaveTextContent(/\d{2}\.000/);
  });
});

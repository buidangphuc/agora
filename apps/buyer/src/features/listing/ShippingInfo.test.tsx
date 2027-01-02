import { render } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ViewAddress } from "@/lib/gateway/addresses";
import { listAddresses } from "@/lib/gateway/addresses";
import { calculateShippingFee } from "@/lib/gateway/orders";
import { provinceName } from "@/lib/provinceName";

import { ShippingInfo, ShippingInfoFallback } from "./ShippingInfo";

vi.mock("@/lib/gateway/addresses", () => ({ listAddresses: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({ calculateShippingFee: vi.fn() }));

function addr(
  id: string,
  provinceName: string,
  isDefault: boolean,
): ViewAddress {
  return {
    id,
    userId: "u1",
    recipientName: "A",
    phone: "0900000000",
    street: "1 Đường A",
    province: provinceName === "Hà Nội" ? 1 : 48,
    provinceName,
    wardCode: provinceName === "Hà Nội" ? "00004" : "20242",
    wardName: "Phường A",
    isDefault,
  };
}

const RULE = {
  shippingFee: 20000,
  isFreeShipping: false,
  estimatedDeliveryAt: null,
  minFee: 20000,
  maxFee: 35000,
  freeShippingFrom: 500000,
};

async function row(signedIn: boolean, shipFromProvince = 0) {
  const shipFromName = await provinceName(shipFromProvince);
  const { container } = render(
    await ShippingInfo({ signedIn, shipFromProvince, shipFromName }),
  );
  return container;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(listAddresses).mockResolvedValue([]);
  vi.mocked(calculateShippingFee).mockResolvedValue(RULE);
});

describe("ShippingInfo (PDP shipping row)", () => {
  it("shows the fee of the province of the default address", async () => {
    vi.mocked(listAddresses).mockResolvedValue([
      addr("a1", "Đà Nẵng", false),
      addr("a2", "Hà Nội", true),
    ]);
    vi.mocked(calculateShippingFee).mockResolvedValue({
      ...RULE,
      shippingFee: 20000,
      isFreeShipping: false,
      estimatedDeliveryAt: null,
    });
    const c = await row(true, 1);
    expect(calculateShippingFee).toHaveBeenCalledWith(1, 1, 0);
    expect(c).toHaveTextContent("Vận chuyển");
    expect(c).toHaveTextContent("500.000");
    expect(c).toHaveTextContent("Hà Nội");
    expect(c).toHaveTextContent("20.000");
    expect(c).not.toHaveTextContent("35.000");
    expect(c).not.toHaveTextContent("Đà Nẵng");
  });

  it("names the sending province for every visitor", async () => {
    const anon = await row(false, 48);
    expect(anon).toHaveTextContent("Gửi từ Đà Nẵng.");
    expect(anon).toHaveTextContent("20.000");
    expect(anon).toHaveTextContent("35.000");

    vi.mocked(listAddresses).mockResolvedValue([addr("a2", "Hà Nội", true)]);
    vi.mocked(calculateShippingFee).mockResolvedValue({
      ...RULE,
      shippingFee: 35000,
      isFreeShipping: false,
      estimatedDeliveryAt: null,
    });
    const signedIn = await row(true, 48);
    expect(signedIn).toHaveTextContent("Gửi từ Đà Nẵng.");
    expect(calculateShippingFee).toHaveBeenCalledWith(48, 1, 0);

    const fallback = render(
      <ShippingInfoFallback shipFromName="Đà Nẵng" quote={RULE} />,
    ).container;
    expect(fallback).toHaveTextContent("Gửi từ Đà Nẵng.");

    for (const code of [0, 999]) {
      const unknown = await row(false, code);
      expect(unknown).toHaveTextContent("35.000");
      expect(unknown).not.toHaveTextContent("Gửi từ");
    }
  });

  it("anonymous gets the range without reading addresses", async () => {
    const c = await row(false);
    expect(c).toHaveTextContent("500.000");
    expect(c).toHaveTextContent("20.000");
    expect(c).toHaveTextContent("35.000");
    expect(listAddresses).not.toHaveBeenCalled();
    expect(calculateShippingFee).toHaveBeenCalledWith(0, 0, 0);
  });

  it("no default address shows the range", async () => {
    vi.mocked(listAddresses).mockResolvedValue([addr("a1", "Đà Nẵng", false)]);
    const c = await row(true);
    expect(c).toHaveTextContent("500.000");
    expect(c).toHaveTextContent("20.000");
    expect(c).toHaveTextContent("35.000");
    expect(calculateShippingFee).toHaveBeenCalledWith(0, 0, 0);
  });

  it("no saved address at all shows the range", async () => {
    const c = await row(true);
    expect(c).toHaveTextContent("35.000");
    expect(calculateShippingFee).toHaveBeenCalledWith(0, 0, 0);
  });

  it("server failure names no amount", async () => {
    vi.mocked(listAddresses).mockResolvedValue([addr("a2", "Hà Nội", true)]);
    vi.mocked(calculateShippingFee).mockResolvedValue(null);
    const c = await row(true);
    expect(calculateShippingFee).toHaveBeenCalledTimes(1);
    expect(c).toHaveTextContent("Phí vận chuyển tính theo địa chỉ");
    expect(c).not.toHaveTextContent("500.000");
    expect(c).not.toHaveTextContent("Hà Nội");
  });
  it("shows the server delivery date (Checkout coherence: the PDP shows the server delivery date)", async () => {
    vi.mocked(listAddresses).mockResolvedValue([addr("a2", "Hà Nội", true)]);
    vi.mocked(calculateShippingFee).mockResolvedValue({
      ...RULE,
      shippingFee: 20000,
      isFreeShipping: false,
      estimatedDeliveryAt: "2026-10-18T10:00:00+07:00",
    });
    const c = await row(true);
    expect(c).toHaveTextContent("Nhận hàng dự kiến 18/10");
  });

  it("formats the date in Ho Chi Minh time (Checkout coherence: the PDP shows the server delivery date)", async () => {
    vi.mocked(listAddresses).mockResolvedValue([addr("a2", "Hà Nội", true)]);
    vi.mocked(calculateShippingFee).mockResolvedValue({
      ...RULE,
      shippingFee: 20000,
      isFreeShipping: false,
      estimatedDeliveryAt: "2026-10-17T18:30:00Z",
    });
    const c = await row(true);
    expect(c).toHaveTextContent("Nhận hàng dự kiến 18/10");
  });

  it("no delivery date without an address (Checkout coherence: the PDP shows no date without an address)", async () => {
    const anon = await row(false);
    expect(anon).not.toHaveTextContent("Nhận hàng dự kiến");
    expect(calculateShippingFee).toHaveBeenLastCalledWith(0, 0, 0);

    vi.mocked(listAddresses).mockResolvedValue([addr("a1", "Đà Nẵng", false)]);
    const noDefault = await row(true);
    expect(noDefault).not.toHaveTextContent("Nhận hàng dự kiến");
    expect(calculateShippingFee).toHaveBeenLastCalledWith(0, 0, 0);
  });

  it("failed or unset delivery date shows nothing (Checkout coherence: a failed or unset delivery date is not invented)", async () => {
    vi.mocked(listAddresses).mockResolvedValue([addr("a2", "Hà Nội", true)]);
    vi.mocked(calculateShippingFee).mockResolvedValue(null);
    const failed = await row(true);
    expect(failed).not.toHaveTextContent("Nhận hàng dự kiến");

    vi.mocked(calculateShippingFee).mockResolvedValue({
      ...RULE,
      shippingFee: 20000,
      isFreeShipping: false,
      estimatedDeliveryAt: null,
    });
    const unset = await row(true);
    expect(unset).toHaveTextContent("20.000");
    expect(unset).not.toHaveTextContent("Nhận hàng dự kiến");
  });
});

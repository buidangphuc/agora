import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ShopBannerField } from "./ShopBannerField";
import { getShopBannerUploadAction } from "./actions";

vi.mock("./actions", () => ({ getShopBannerUploadAction: vi.fn() }));

const MB = 1024 * 1024;
const fetchMock = vi.fn();

function Harness({
  initial = "",
  onValue,
}: {
  initial?: string;
  onValue?: (v: string) => void;
}) {
  const [v, setV] = useState(initial);
  return (
    <ShopBannerField
      shopId="shop-1"
      value={v}
      onChange={(key: string, preview: string) => {
        setV(preview);
        onValue?.(key);
      }}
    />
  );
}

const fileOf = (size: number, type: string, name = "b.bin") =>
  new File([new Uint8Array(size)], name, { type });
const pick = (f: File) =>
  fireEvent.change(screen.getByLabelText(/Banner/), { target: { files: [f] } });
const preview = () => screen.queryByRole("img", { name: /Banner/ });

beforeEach(() => {
  vi.clearAllMocks();
  fetchMock.mockResolvedValue({ ok: true, status: 200 });
  vi.stubGlobal("fetch", fetchMock);
  URL.createObjectURL = vi.fn(() => "blob:banner-new");
  vi.mocked(getShopBannerUploadAction).mockResolvedValue({
    ok: true,
    data: { uploadUrl: "http://put/x", imageKey: "shop-1/k1" },
  });
});
afterEach(() => vi.unstubAllGlobals());

describe("ShopBannerField", () => {
  it("Seller shop UI: an accepted banner is uploaded and previewed — uploads and previews", async () => {
    const onValue = vi.fn();
    render(<Harness onValue={onValue} />);
    pick(fileOf(2 * MB, "image/png", "a.png"));
    await waitFor(() =>
      expect(preview()).toHaveAttribute("src", "blob:banner-new"),
    );
    expect(getShopBannerUploadAction).toHaveBeenCalledTimes(1);
    expect(getShopBannerUploadAction).toHaveBeenCalledWith(
      "shop-1",
      "image/png",
      2 * MB,
    );
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0][0]).toBe("http://put/x");
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: "PUT" });
    expect(onValue).toHaveBeenLastCalledWith("shop-1/k1");
  });

  it("Seller shop UI: a wrong type or oversize banner is refused before upload — type and size refused", async () => {
    const onValue = vi.fn();
    render(<Harness onValue={onValue} />);
    pick(fileOf(1024, "application/pdf", "a.pdf"));
    expect(
      await screen.findByText("Chỉ chấp nhận ảnh JPEG, PNG hoặc WebP."),
    ).toBeInTheDocument();
    pick(fileOf(10 * MB + 1, "image/png", "big.png"));
    expect(
      await screen.findByText("Kích thước file không vượt quá 10MB."),
    ).toBeInTheDocument();
    pick(fileOf(0, "image/png", "empty.png"));
    expect(
      await screen.findByText("File ảnh không có dữ liệu."),
    ).toBeInTheDocument();
    expect(getShopBannerUploadAction).toHaveBeenCalledTimes(0);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(onValue).not.toHaveBeenCalled();
  });

  it("Seller shop UI: a file of exactly 10 MB is accepted — 10 MB boundary accepted", async () => {
    render(<Harness />);
    pick(fileOf(10 * MB, "image/webp", "ok.webp"));
    await waitFor(() =>
      expect(getShopBannerUploadAction).toHaveBeenCalledTimes(1),
    );
    expect(getShopBannerUploadAction).toHaveBeenCalledWith(
      "shop-1",
      "image/webp",
      10 * MB,
    );
  });

  it("Seller shop UI: a failed upload keeps the previous banner — failed upload keeps previous banner", async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 500 });
    const onValue = vi.fn();
    render(<Harness initial="http://pub/B.png" onValue={onValue} />);
    pick(fileOf(1024, "image/png", "a.png"));
    expect(
      await screen.findByText("Tải tệp thất bại, vui lòng thử lại."),
    ).toBeInTheDocument();
    expect(preview()).toHaveAttribute("src", "http://pub/B.png");
    expect(onValue).not.toHaveBeenCalled();
  });

  it("Seller shop UI: removing the banner clears it — remove clears value", async () => {
    const onValue = vi.fn();
    render(<Harness initial="http://pub/B.png" onValue={onValue} />);
    fireEvent.click(screen.getByRole("button", { name: "Xóa banner" }));
    expect(onValue).toHaveBeenLastCalledWith("");
    await waitFor(() => expect(preview()).toBeNull());
  });
});

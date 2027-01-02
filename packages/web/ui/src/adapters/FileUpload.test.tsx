import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { FileUpload } from "./FileUpload";

const FAILED = "Tải tệp thất bại, vui lòng thử lại.";
const file = (name: string, size = 10, type = "image/png") =>
  new File([new Uint8Array(size)], name, { type });
const input = () => screen.getByLabelText<HTMLInputElement>(/^Ảnh/);
const pick = (...files: File[]) =>
  act(async () => {
    fireEvent.change(input(), { target: { files } });
  });
const keys = (container: HTMLElement) =>
  Array.from(
    container.querySelectorAll<HTMLInputElement>('input[name="keys"]'),
    (node) => node.value,
  );

beforeEach(() => {
  URL.createObjectURL = vi.fn(() => "blob:preview");
  URL.revokeObjectURL = vi.fn();
});
afterEach(() => vi.restoreAllMocks());

describe("FileUpload", () => {
  it("refuses a large file and retries a failed one", async () => {
    const upload = vi
      .fn()
      .mockRejectedValueOnce(new Error("down"))
      .mockResolvedValue("k1");
    const { container } = render(
      <FileUpload
        label="Ảnh"
        name="keys"
        maxFiles={3}
        maxBytes={1024 * 1024}
        upload={upload}
      />,
    );
    expect(screen.getByText("Tối đa 3 tệp, mỗi tệp 1 MB.")).toBeInTheDocument();

    await pick(file("big.png", 1024 * 1024 + 1), file("a.png"));
    expect(screen.getByText("Tệp lớn hơn 1 MB.")).toBeInTheDocument();
    expect(screen.getByText(FAILED)).toBeInTheDocument();
    expect(upload).toHaveBeenCalledTimes(1);
    expect(
      screen.queryByRole("button", { name: "Thử lại big.png" }),
    ).toBeNull();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Thử lại a.png" }));
    });
    expect(screen.queryByText(FAILED)).toBeNull();
    expect(keys(container)).toEqual(["k1"]);
  });

  it("shows preview and progress, blocks the form while it runs, and removes", async () => {
    let finish = (_key: string) => {};
    const onChange = vi.fn();
    const upload = vi.fn(
      (_file: File, onProgress: (percent: number) => void) => {
        onProgress(40);
        return new Promise<string>((resolve) => {
          finish = resolve;
        });
      },
    );
    render(
      <FileUpload
        label="Ảnh"
        maxBytes={100}
        upload={upload}
        onChange={onChange}
      />,
    );
    await pick(file("a.png"));
    expect(
      screen.getByRole("progressbar", { name: "Đang tải a.png" }),
    ).toHaveAttribute("value", "40");
    expect(screen.getByRole("img", { name: "a.png" })).toHaveAttribute(
      "src",
      "blob:preview",
    );
    expect(input().validationMessage).toBe("Đang tải tệp lên.");

    await act(async () => finish("k1"));
    expect(input().validationMessage).toBe("");
    expect(onChange).toHaveBeenLastCalledWith(["k1"]);

    fireEvent.click(screen.getByRole("button", { name: "Xóa a.png" }));
    expect(onChange).toHaveBeenLastCalledWith([]);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:preview");
  });

  it("takes no more files than the limit and needs one when required", async () => {
    const upload = vi.fn().mockResolvedValue("k");
    render(
      <FileUpload
        label="Ảnh"
        required
        maxFiles={2}
        maxBytes={100}
        upload={upload}
        defaultFiles={[{ key: "old", name: "cũ.png" }]}
      />,
    );
    await pick(file("a.png"), file("b.png"));
    expect(upload).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Chỉ được chọn tối đa 2 tệp.")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Xóa cũ.png" }));
    fireEvent.click(screen.getByRole("button", { name: "Xóa a.png" }));
    expect(input().validationMessage).toBe("Chọn tệp.");
  });

  it("replaces the file when only one is allowed", async () => {
    const upload = vi.fn().mockResolvedValueOnce("k1").mockResolvedValue("k2");
    const onChange = vi.fn();
    render(
      <FileUpload
        label="Ảnh"
        maxBytes={100}
        upload={upload}
        onChange={onChange}
      />,
    );
    await pick(file("a.png"));
    await pick(file("b.png"));
    expect(onChange).toHaveBeenLastCalledWith(["k2"]);
  });

  it("keeps the stored file when the new one is refused or fails", async () => {
    const upload = vi
      .fn()
      .mockRejectedValueOnce(new Error("down"))
      .mockResolvedValue("k2");
    const onChange = vi.fn();
    const { container } = render(
      <FileUpload
        label="Ảnh"
        name="keys"
        maxBytes={100}
        upload={upload}
        onChange={onChange}
        defaultFiles={[{ key: "old", name: "cũ.png" }]}
      />,
    );
    await pick(file("big.png", 101));
    expect(screen.getByText("Tệp lớn hơn 1 KB.")).toBeInTheDocument();
    expect(keys(container)).toEqual(["old"]);

    await pick(file("a.png"));
    expect(screen.getByText(FAILED)).toBeInTheDocument();
    expect(keys(container)).toEqual(["old"]);
    expect(onChange).not.toHaveBeenCalled();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Thử lại a.png" }));
    });
    expect(keys(container)).toEqual(["k2"]);
    expect(screen.queryByText("cũ.png")).toBeNull();
    expect(onChange.mock.calls).toEqual([[["k2"]]]);
  });
});

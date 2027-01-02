import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { UploadRefused, uploadPicture } from "@/lib/upload/pictures";
import { pickPng } from "@/test/pickFile";
import { setupUser } from "@/test/user";

import { PictureField } from "./PictureField";

vi.mock("@/lib/upload/pictures", async (original) => ({
  ...(await original<typeof import("@/lib/upload/pictures")>()),
  uploadPicture: vi.fn(),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(console, "error").mockImplementation(() => {});
});

function setup() {
  const onChange = vi.fn();
  render(<PictureField purpose="REVIEW" label="Ảnh" onChange={onChange} />);
  return { onChange, user: setupUser() };
}

describe("PictureField", () => {
  it("states the limits and takes the three picture types", async () => {
    setup();
    expect(screen.getByText("Tối đa 5 tệp, mỗi tệp 5 MB.")).toBeInTheDocument();
    expect(screen.getByLabelText("Ảnh")).toHaveAttribute(
      "accept",
      "image/jpeg,image/png,image/webp",
    );
    expect(await violations(document.body)).toEqual([]);
  });

  it("uploads, reports the keys and drops a removed picture", async () => {
    vi.mocked(uploadPicture).mockResolvedValue("k1");
    const { onChange, user } = setup();
    pickPng(screen.getByLabelText("Ảnh"));
    await vi.waitFor(() => expect(onChange).toHaveBeenLastCalledWith(["k1"]));
    await user.click(screen.getByRole("button", { name: "Xóa a.png" }));
    expect(onChange).toHaveBeenLastCalledWith([]);
  });

  it("offers a retry after a failed upload", async () => {
    vi.mocked(uploadPicture)
      .mockRejectedValueOnce(new Error("store"))
      .mockResolvedValueOnce("k2");
    const { onChange, user } = setup();
    pickPng(screen.getByLabelText("Ảnh"));
    await user.click(
      await screen.findByRole("button", { name: "Thử lại a.png" }),
    );
    await vi.waitFor(() => expect(onChange).toHaveBeenLastCalledWith(["k2"]));
  });

  it("shows the words of a refused grant", async () => {
    vi.mocked(uploadPicture).mockRejectedValue(
      new UploadRefused("Bạn đã tải quá nhiều ảnh."),
    );
    const { user } = setup();
    pickPng(screen.getByLabelText("Ảnh"));
    expect(
      await screen.findByText("Bạn đã tải quá nhiều ảnh."),
    ).toBeInTheDocument();
  });

  it("drops the words of a refused grant with the removed picture", async () => {
    vi.mocked(uploadPicture).mockRejectedValue(
      new UploadRefused("Loại tệp không được nhận."),
    );
    const { user } = setup();
    pickPng(screen.getByLabelText("Ảnh"));
    await user.click(await screen.findByRole("button", { name: "Xóa a.png" }));
    expect(screen.queryByText("Loại tệp không được nhận.")).toBeNull();
    expect(screen.getByLabelText("Ảnh")).not.toHaveAttribute("aria-invalid");
  });
});

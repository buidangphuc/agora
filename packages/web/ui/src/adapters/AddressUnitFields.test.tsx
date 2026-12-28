import * as units from "@fe-platform/contract/admin-units";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@fe-platform/config/test-user";
import { AddressUnitFields, type AddressUnits } from "./AddressUnitFields";

vi.mock("@fe-platform/contract/admin-units", { spy: true });

afterEach(() => vi.restoreAllMocks());

const HA_NOI = { province: 1, wardCode: "00004" };

function Harness({ initial }: { initial?: AddressUnits }) {
  const [value, setValue] = useState(initial ?? { province: 0, wardCode: "" });
  return (
    <form aria-label="Địa chỉ">
      <AddressUnitFields value={value} onChange={setValue} errors={{}} />
    </form>
  );
}

const box = (name: RegExp) => screen.findByRole("combobox", { name });
const held = () => {
  const data = new FormData(screen.getByRole<HTMLFormElement>("form"));
  return { province: data.get("province"), wardCode: data.get("wardCode") };
};
const EMPTY = { province: "", wardCode: "" };

type User = ReturnType<typeof setupUser>;

async function pick(user: User, field: RegExp, typed: string, option: string) {
  const input = await box(field);
  await waitFor(() => expect(input).toBeEnabled());
  await user.click(input);
  await user.clear(input);
  await user.type(input, typed);
  await user.click(await screen.findByRole("option", { name: option }));
}

async function pickOldWard(user: User, ward: string) {
  await user.click(screen.getByRole("tab", { name: "Địa chỉ cũ" }));
  await pick(user, /Tỉnh \/ Thành phố cũ/, "ha noi", "Thành phố Hà Nội");
  await pick(user, /Quận \/ Huyện cũ/, "ba dinh", "Quận Ba Đình");
  await pick(user, /Phường \/ Xã cũ/, ward, ward);
}

describe("AddressUnitFields", () => {
  it("finds province and ward without accents", async () => {
    const user = setupUser();
    render(<Harness />);
    expect(await box(/Phường \/ Xã/)).toBeDisabled();
    await pick(user, /Tỉnh \/ Thành phố/, "ha noi", "Hà Nội");
    await pick(user, /Phường \/ Xã/, "BA DINH", "Phường Ba Đình");
    expect(held()).toEqual({ province: "1", wardCode: "00004" });
    expect(await box(/Phường \/ Xã/)).toHaveValue("Phường Ba Đình");
  });

  it("clears the ward when the province changes", async () => {
    const user = setupUser();
    render(<Harness initial={HA_NOI} />);
    await waitFor(async () =>
      expect(await box(/Phường \/ Xã/)).toHaveValue("Phường Ba Đình"),
    );
    await pick(user, /Tỉnh \/ Thành phố/, "da nang", "Đà Nẵng");
    expect(held()).toEqual({ province: "48", wardCode: "" });
    const ward = await box(/Phường \/ Xã/);
    expect(ward).toHaveValue("");
    await user.click(ward);
    expect(screen.getAllByRole("option")).toHaveLength(94);
    expect(screen.queryByRole("option", { name: "Phường Ba Đình" })).toBeNull();
  });

  it("does not take a typed name that is not chosen", async () => {
    const user = setupUser();
    render(<Harness />);
    const province = await box(/Tỉnh \/ Thành phố/);
    await waitFor(() => expect(province).toBeEnabled());
    await user.type(province, "Sài Gòn");
    expect(screen.getByText("Không tìm thấy kết quả.")).toBeVisible();
    await user.tab();
    expect(province).toHaveValue("");
    expect(held()).toEqual(EMPTY);
  });

  it("works with the keyboard and Escape closes only the list", async () => {
    const user = setupUser();
    const onClose = vi.fn();
    render(
      <Modal isOpen onClose={onClose} title="Địa chỉ mới">
        <Harness />
      </Modal>,
    );
    const province = await box(/Tỉnh \/ Thành phố/);
    await waitFor(() => expect(province).toBeEnabled());
    await user.click(province);
    await user.keyboard("{ArrowDown}{ArrowDown}");
    const marked = screen.getByRole("option", { name: "Cao Bằng" });
    expect(province).toHaveAttribute("aria-activedescendant", marked.id);
    await user.keyboard("{Enter}");
    expect(held().province).toBe("4");
    expect(screen.queryByRole("listbox")).toBeNull();

    await user.keyboard("{ArrowDown}");
    expect(screen.getByRole("listbox")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(onClose).not.toHaveBeenCalled();
    expect(held().province).toBe("4");
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("offers a retry when the units cannot be loaded", async () => {
    const user = setupUser();
    vi.mocked(units.loadAdminUnits).mockRejectedValueOnce(new Error("chunk"));
    render(<Harness />);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không tải được danh sách tỉnh thành.",
    );
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await pick(user, /Tỉnh \/ Thành phố/, "hue", "Huế");
    expect(held().province).toBe("46");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("loads the old units only for their tab", async () => {
    const user = setupUser();
    render(<Harness />);
    await box(/Tỉnh \/ Thành phố/);
    expect(units.loadLegacyUnits).not.toHaveBeenCalled();
    await user.click(screen.getByRole("tab", { name: "Địa chỉ cũ" }));
    expect(units.loadLegacyUnits).toHaveBeenCalledTimes(1);
  });

  it("fills in the only successor of an old ward", async () => {
    const user = setupUser();
    render(<Harness />);
    await pickOldWard(user, "Phường Phúc Xá");
    expect(held()).toEqual({ province: "1", wardCode: "00097" });
    expect(screen.getByRole("status")).toHaveTextContent(
      "Phường Hồng Hà, Hà Nội",
    );
    await user.click(screen.getByRole("tab", { name: "Địa chỉ hiện nay" }));
    expect(await box(/Phường \/ Xã/)).toHaveValue("Phường Hồng Hà");
  });

  it("asks when an old ward has several successors", async () => {
    const user = setupUser();
    render(<Harness />);
    await pickOldWard(user, "Phường Điện Biên");
    const choice = screen.getByRole("group", { name: /thuộc nhiều phường/ });
    const radios = within(choice).getAllByRole("radio");
    expect(radios).toHaveLength(4);
    for (const radio of radios) expect(radio).not.toBeChecked();
    expect(held()).toEqual(EMPTY);
    await user.click(
      within(choice).getByRole("radio", { name: "Phường Hoàn Kiếm, Hà Nội" }),
    );
    expect(held()).toEqual({ province: "1", wardCode: "00070" });
  });

  it("clears the result when an old unit changes", async () => {
    const user = setupUser();
    render(<Harness />);
    await pickOldWard(user, "Phường Phúc Xá");
    await pick(user, /Quận \/ Huyện cũ/, "hoan kiem", "Quận Hoàn Kiếm");
    expect(held()).toEqual(EMPTY);
    expect(await box(/Phường \/ Xã cũ/)).toHaveValue("");
  });

  it("knows an old island district without wards", async () => {
    const user = setupUser();
    render(<Harness />);
    await user.click(screen.getByRole("tab", { name: "Địa chỉ cũ" }));
    await pick(user, /Tỉnh \/ Thành phố cũ/, "vung tau", BA_RIA);
    await pick(user, /Quận \/ Huyện cũ/, "con dao", "Huyện Côn Đảo");
    await pick(user, /Phường \/ Xã cũ/, "ca huyen", "Cả huyện (không chia xã)");
    expect(held()).toEqual({ province: "79", wardCode: "26732" });
  });

  it("has no axe violations in both tabs and with an open list", async () => {
    const user = setupUser();
    render(<Harness initial={HA_NOI} />);
    const province = await box(/Tỉnh \/ Thành phố/);
    await waitFor(() => expect(province).toHaveValue("Hà Nội"));
    await user.click(province);
    expect(await violations(document.body)).toEqual([]);
    await pickOldWard(user, "Phường Điện Biên");
    expect(await violations(document.body)).toEqual([]);
  });
});

const BA_RIA = "Tỉnh Bà Rịa - Vũng Tàu";

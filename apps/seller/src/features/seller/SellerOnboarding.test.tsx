import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SellerAccessDenied } from "./SellerAccessDenied";
import { SellerOnboarding } from "./SellerOnboarding";
import { SELLER_TERMS_VERSION } from "./domain/onboardingTerms";
import { acceptSellerTerms } from "./onboarding";

vi.mock("./onboarding", () => ({ acceptSellerTerms: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/AddressUnitFields", () => ({
  AddressUnitFields: ({
    onChange,
    errors,
  }: {
    onChange: (v: { province: number; wardCode: string }) => void;
    errors: { province?: string; wardCode?: string };
  }) => (
    <div>
      <button
        type="button"
        onClick={() => onChange({ province: 79, wardCode: "26740" })}
      >
        chọn nơi gửi
      </button>
      <p>{errors.province}</p>
      <p>{errors.wardCode}</p>
    </div>
  ),
}));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

const ACCEPT = "Đồng ý và trở thành Người Bán";

const pickPlace = () =>
  fireEvent.click(screen.getByRole("button", { name: "chọn nơi gửi" }));
const shop = (name: string) => ({ name, province: 79, wardCode: "26740" });

beforeEach(() => vi.clearAllMocks());

describe("SellerOnboarding", () => {
  it("[Seller onboarding UI: a buyer sees the onboarding screen] shows terms text, version and the accept button", () => {
    render(<SellerOnboarding suggestedName="Shop An" />);
    expect(SELLER_TERMS_VERSION).toBeTruthy();
    expect(
      screen.getByText(new RegExp(SELLER_TERMS_VERSION)),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: ACCEPT })).toBeEnabled();
    expect(screen.queryByText("Cần tài khoản Người Bán")).toBeNull();
  });

  it("[Seller onboarding UI: the accept button is disabled while pending] button disabled while pending", async () => {
    let release: (v: { error: string }) => void = () => {};
    vi.mocked(acceptSellerTerms).mockImplementation(
      () =>
        new Promise((r) => {
          release = r;
        }),
    );
    render(<SellerOnboarding suggestedName="Shop An" />);
    pickPlace();
    const button = screen.getByRole("button", { name: ACCEPT });
    fireEvent.click(button);
    expect(button).toBeDisabled();
    fireEvent.click(button);
    expect(acceptSellerTerms).toHaveBeenCalledTimes(1);
    expect(acceptSellerTerms).toHaveBeenCalledWith(
      SELLER_TERMS_VERSION,
      shop("Shop An"),
    );
    await act(async () => {
      release({ error: "Không thể hoàn tất, thử lại sau" });
    });
    expect(screen.getByRole("button", { name: ACCEPT })).toBeEnabled();
  });

  it("[Seller onboarding UI: an unknown terms version shows an error] error result shows a visible line and re-enables the button", async () => {
    vi.mocked(acceptSellerTerms).mockResolvedValue({
      error: "Không thể xác nhận điều khoản",
    });
    render(<SellerOnboarding suggestedName="Shop An" />);
    pickPlace();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: ACCEPT }));
    });
    expect(
      screen.getByText("Không thể xác nhận điều khoản"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: ACCEPT })).toBeEnabled();
  });

  it("[Seller onboarding UI: a restricted account sees no onboarding button] denied result swaps to the denied notice without the button", async () => {
    vi.mocked(acceptSellerTerms).mockResolvedValue({ error: "denied" });
    render(<SellerOnboarding suggestedName="Shop An" />);
    pickPlace();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: ACCEPT }));
    });
    expect(screen.queryByRole("button", { name: ACCEPT })).toBeNull();
    expect(screen.queryByText("denied")).toBeNull();
    expect(
      screen.getByRole("link", { name: "Về trang mua sắm" }),
    ).toBeInTheDocument();
  });

  it("[Seller onboarding UI: the screens offer the shopping and logout actions] onboarding and denied notice offer shopping and logout", () => {
    const { unmount } = render(<SellerOnboarding suggestedName="Shop An" />);
    expect(
      screen.getByRole("link", { name: "Về trang mua sắm" }),
    ).toHaveAttribute("href", "http://localhost:3000/");
    expect(
      screen.getByRole("button", { name: "Đăng xuất" }),
    ).toBeInTheDocument();
    unmount();
    render(<SellerAccessDenied restricted />);
    expect(
      screen.getByRole("link", { name: "Về trang mua sắm" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Đăng xuất" }),
    ).toBeInTheDocument();
  });

  it("sends the name the buyer typed over the suggestion", async () => {
    vi.mocked(acceptSellerTerms).mockResolvedValue({ error: "failed" });
    render(<SellerOnboarding suggestedName="Shop An" />);
    const field = screen.getByLabelText(/Tên shop/);
    expect(field).toHaveValue("Shop An");
    expect(field).toBeRequired();
    fireEvent.change(field, { target: { value: "Gốm Bát Tràng" } });
    pickPlace();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: ACCEPT }));
    });
    expect(acceptSellerTerms).toHaveBeenCalledWith(
      SELLER_TERMS_VERSION,
      shop("Gốm Bát Tràng"),
    );
  });

  it("an invalid shop name is shown at the field and sends nothing", async () => {
    render(<SellerOnboarding suggestedName="" />);
    expect(screen.getByLabelText(/Tên shop/)).toHaveValue("");
    pickPlace();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: ACCEPT }));
    });
    expect(screen.getByText("Nhập tên gian hàng.")).toBeInTheDocument();
    expect(screen.getByLabelText(/Tên shop/)).toBeInvalid();
    expect(acceptSellerTerms).not.toHaveBeenCalled();
  });

  it("[Terms link opens the seller terms page] the terms link targets the buyer seller-terms page in a new tab", () => {
    const { container } = render(<SellerOnboarding suggestedName="Shop An" />);
    const link = container.querySelector(
      'a[href="http://localhost:3000/dieu-khoan-nguoi-ban"]',
    );
    expect(link).not.toBeNull();
    expect(link).toHaveAttribute("target", "_blank");
    expect(link?.getAttribute("rel") ?? "").toContain("noopener");
  });

  it("asks for the place and says that the ward is not shown", async () => {
    render(<SellerOnboarding suggestedName="Shop An" />);
    expect(
      screen.getByText("Phường / xã không hiển thị cho người mua."),
    ).toBeInTheDocument();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: ACCEPT }));
    });
    expect(screen.getByText("Chọn tỉnh / thành phố.")).toBeInTheDocument();
    expect(screen.getByText("Chọn phường / xã.")).toBeInTheDocument();
    expect(acceptSellerTerms).not.toHaveBeenCalled();
  });
});

import {
  KycDocumentType,
  KycRejectReason,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listKycSubmissions } from "@/lib/gateway/kyc";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import KycPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/kyc", () => ({
  listKycSubmissions: vi.fn(),
  getKycDocumentUrl: vi.fn(),
  reviewKyc: vi.fn(),
}));
vi.mock("@/features/admin/kycActions", () => ({
  viewKycDocumentAction: vi.fn(),
  reviewKycAction: vi.fn(),
}));

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "M", scopes });

const open = async (params: Record<string, string> = {}) =>
  KycPage({ searchParams: Promise.resolve(params) });

const kycRow = {
  id: "k-1",
  userId: "u-seller-9",
  documentType: KycDocumentType.NATIONAL_ID,
  status: "PENDING" as const,
  documentCount: 2,
  rejectReason: KycRejectReason.UNSPECIFIED,
  createdAt: "2026-10-05T17:00:00.000Z",
  reviewedAt: "",
};

beforeEach(() => {
  vi.clearAllMocks();
  as("kyc.view");
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listKycSubmissions).mockResolvedValue({
    status: "ok",
    items: [kycRow],
    nextCursor: "",
  });
});

describe("the page of the seller documents", () => {
  it("kyc page: anonymous visitor redirects and calls no RPC (KYC queue: Anonymous visitor is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(await open()).toBeNull();
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/kyc", {});
    expect(listKycSubmissions).not.toHaveBeenCalled();
  });

  it("kyc page: without kyc.view shows the 403 result and calls no RPC (KYC queue: Non-admin sees the 403 result)", async () => {
    as("admin");
    render(await open());
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listKycSubmissions).not.toHaveBeenCalled();
  });

  it("kyc page: gateway PermissionDenied renders the 403 result (KYC queue: Gateway refusal is shown as the same 403)", async () => {
    vi.mocked(listKycSubmissions).mockResolvedValue({ status: "forbidden" });
    render(await open());
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
  });

  it("kyc page: Unauthenticated redirects to login (KYC queue: Expired session is sent to login)", async () => {
    vi.mocked(listKycSubmissions).mockResolvedValue({
      status: "unauthenticated",
    });
    expect(await open()).toBeNull();
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/kyc", {});
  });

  it("kyc page: list failure shows the retry alert (KYC queue: List failure shows a retry message)", async () => {
    vi.mocked(listKycSubmissions).mockResolvedValue({ status: "unavailable" });
    const { container } = render(await open());
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách hồ sơ xác minh. Vui lòng thử lại sau.",
    );
    expect(container.innerHTML).not.toMatch(/ConnectError|dial tcp/);
  });

  it("kyc page: lists PENDING by default (KYC queue: Pending submissions are listed oldest first)", async () => {
    render(await open());
    expect(listKycSubmissions).toHaveBeenCalledWith("PENDING", "");
    expect(screen.getByText("u-seller-9")).toBeInTheDocument();
  });

  it("kyc page: forwards status and cursor (KYC queue: Decided submissions are reachable through the filter)", async () => {
    render(await open({ status: "rejected", cursor: "c7" }));
    expect(listKycSubmissions).toHaveBeenCalledWith("REJECTED", "c7");
  });

  it("kyc page: hands the permissions of the member to the queue", async () => {
    const view = render(await open());
    expect(screen.queryByRole("button", { name: "Duyệt" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Xem tài liệu 1" })).toBeNull();
    view.unmount();

    as("kyc.view", "kyc.open_document", "kyc.decide");
    render(await open());
    expect(screen.getByRole("button", { name: "Duyệt" })).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Xem tài liệu 1" }),
    ).toBeInTheDocument();
  });

  it("sends no referrer", () => {
    expect(metadata.referrer).toBe("no-referrer");
  });
});

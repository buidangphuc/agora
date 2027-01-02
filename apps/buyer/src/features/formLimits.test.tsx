import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/",
}));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));
vi.mock("@/features/address/actions", () => ({}));
vi.mock("@/features/engagement/actions", () => ({}));
vi.mock("@/features/listing/qa/actions", () => ({}));
vi.mock("@fe-platform/ui/adapters/AddressUnitFields", () => ({
  AddressUnitFields: () => null,
}));

import { AddressModal } from "@/features/address/AddressModal";
import { AddToCollectionButton } from "@/features/engagement/AddToCollectionButton";
import { CollectionsManager } from "@/features/engagement/CollectionsManager";
import { QAAnswerForm } from "@/features/listing/qa/QAAnswerForm";
import { QAAskForm } from "@/features/listing/qa/QAAskForm";

describe("limits of the buyer forms", () => {
  it("address name and street", () => {
    render(<AddressModal onClose={() => {}} />);
    expect(screen.getByLabelText(/Họ và tên/)).toHaveAttribute(
      "maxlength",
      "80",
    );
    expect(screen.getByLabelText(/Địa chỉ chi tiết/)).toHaveAttribute(
      "maxlength",
      "200",
    );
  });

  it("collection name, in both forms", () => {
    render(<CollectionsManager initialCollections={[]} />);
    expect(screen.getByLabelText("Tên bộ sưu tập")).toHaveAttribute(
      "maxlength",
      "80",
    );
    render(
      <AddToCollectionButton listingId="l1" initialCollections={[]} loggedIn />,
    );
    fireEvent.click(screen.getByTestId("add-to-collection"));
    expect(screen.getByLabelText("Tên bộ sưu tập mới")).toHaveAttribute(
      "maxlength",
      "80",
    );
  });

  it("question and answer are counted", () => {
    render(<QAAskForm listingId="l1" />);
    expect(screen.getByText("0/1000")).toBeInTheDocument();
    render(<QAAnswerForm listingId="l1" questionId="q1" />);
    fireEvent.click(screen.getByTestId("qa-answer-toggle"));
    expect(screen.getAllByText("0/1000")).toHaveLength(2);
  });
});

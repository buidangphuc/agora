import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createBatchAction } from "./batchActions";
import { CreateBatchForm } from "./CreateBatchForm";

vi.mock("./batchActions", () => ({ createBatchAction: vi.fn() }));

const GENERAL = "Không tạo được lô";

function fill() {
  fireEvent.change(screen.getByLabelText("Kích thước lô"), {
    target: { value: "50" },
  });
  fireEvent.change(screen.getByLabelText("Tiêu chí"), {
    target: { value: "groundedness" },
  });
  fireEvent.change(screen.getByLabelText("Đối tượng"), {
    target: { value: "synthetic" },
  });
  fireEvent.click(screen.getByLabelText("Giá (price)"));
  fireEvent.click(screen.getByLabelText("Tồn kho (stock)"));
  for (const label of ["Tỷ lệ gold", "Tỷ lệ lặp lại", "Tỷ lệ gán đôi"]) {
    fireEvent.change(screen.getByLabelText(label), {
      target: { value: "0.1" },
    });
  }
}

const submit = () =>
  fireEvent.click(screen.getByRole("button", { name: "Tạo lô" }));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

describe("CreateBatchForm", () => {
  it("submits the entered values and shows the batch id (Eval admin UI: A valid batch is created)", async () => {
    vi.mocked(createBatchAction).mockResolvedValue({
      ok: true,
      data: { batchId: "b-42" },
    });
    render(<CreateBatchForm />);
    fill();
    submit();
    await waitFor(() =>
      expect(screen.getByTestId("batch-id")).toHaveTextContent("b-42"),
    );
    expect(createBatchAction).toHaveBeenCalledTimes(1);
    expect(createBatchAction).toHaveBeenCalledWith({
      size: 50,
      criterion: "groundedness",
      audience: "synthetic",
      features: ["price", "stock"],
      goldRatio: 0.1,
      repeatRatio: 0.1,
      doubleRatio: 0.1,
    });
  });

  it("offers only the allowed enum values", () => {
    render(<CreateBatchForm />);
    const values = (label: string) =>
      Array.from(
        (screen.getByLabelText(label) as HTMLSelectElement).options,
      ).map((o) => o.value);
    expect(values("Tiêu chí")).toEqual([
      "relevance",
      "groundedness",
      "safety_scope",
      "language_tone",
    ]);
    expect(values("Đối tượng")).toEqual(["synthetic", "real", "both"]);
    const boxes = screen.getAllByRole("checkbox") as HTMLInputElement[];
    expect(boxes.map((b) => b.value)).toEqual([
      "price",
      "stock",
      "returns",
      "cod",
      "general",
    ]);
  });

  it("says labeler batches are served synthetic-only next to the audience", () => {
    render(<CreateBatchForm />);
    expect(screen.getByLabelText("Đối tượng")).toHaveAccessibleDescription(
      /chỉ dùng dữ liệu tổng hợp/,
    );
  });

  it("shows each field error and keeps the values (Eval admin UI: Out-of-range values are refused)", async () => {
    vi.mocked(createBatchAction).mockResolvedValue({
      ok: false,
      error: "Dữ liệu không hợp lệ",
      fieldErrors: {
        size: "Kích thước phải từ 1 đến 500",
        goldRatio: "Tỷ lệ phải từ 0 đến 0.5",
      },
    });
    render(<CreateBatchForm />);
    fill();
    fireEvent.change(screen.getByLabelText("Kích thước lô"), {
      target: { value: "501" },
    });
    fireEvent.change(screen.getByLabelText("Tỷ lệ gold"), {
      target: { value: "0.6" },
    });
    submit();
    await waitFor(() =>
      expect(screen.getByLabelText("Kích thước lô")).toHaveAccessibleDescription(
        "Kích thước phải từ 1 đến 500",
      ),
    );
    expect(screen.getByLabelText("Tỷ lệ gold")).toHaveAccessibleDescription(
      "Tỷ lệ phải từ 0 đến 0.5",
    );
    expect(screen.getByLabelText("Tỷ lệ lặp lại")).not.toHaveAccessibleDescription(
      "Tỷ lệ phải từ 0 đến 0.5",
    );
    expect(screen.getByLabelText("Kích thước lô")).toHaveValue("501");
    expect(screen.queryByText(GENERAL)).toBeNull();
    expect(screen.queryByTestId("batch-id")).toBeNull();
  });

  it("shows a gateway field error on that field only (Eval admin UI: The gateway reports a field error)", async () => {
    vi.mocked(createBatchAction).mockResolvedValue({
      ok: false,
      error: "Dữ liệu không hợp lệ",
      fieldErrors: { size: "Giá trị không hợp lệ" },
    });
    render(<CreateBatchForm />);
    fill();
    submit();
    await waitFor(() =>
      expect(screen.getByLabelText("Kích thước lô")).toHaveAccessibleDescription(
        "Giá trị không hợp lệ",
      ),
    );
    expect(screen.queryByText(GENERAL)).toBeNull();
    expect(screen.queryByText("Dữ liệu không hợp lệ")).toBeNull();
    expect(screen.getByLabelText("Kích thước lô")).toHaveValue("50");
    expect(screen.getByLabelText("Tiêu chí")).toHaveValue("groundedness");
  });

  it("shows the general message once and keeps the values (Eval admin UI: No eligible traces shows the general message)", async () => {
    vi.mocked(createBatchAction).mockResolvedValue({
      ok: false,
      error: GENERAL,
    });
    render(<CreateBatchForm />);
    fill();
    submit();
    await waitFor(() => expect(screen.getAllByText(GENERAL)).toHaveLength(1));
    expect(screen.getByLabelText("Kích thước lô")).toHaveValue("50");
    expect(screen.getByLabelText("Giá (price)")).toBeChecked();
    expect(screen.getByLabelText("Tỷ lệ gán đôi")).toHaveValue("0.1");
    expect(screen.getByLabelText("Kích thước lô")).not.toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });
});

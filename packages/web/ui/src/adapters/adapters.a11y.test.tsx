import { act, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { Alert } from "./Alert";
import { Button } from "./Button";
import { Checkbox } from "./Checkbox";
import { ConfirmDialog } from "./ConfirmDialog";
import { Drawer } from "./Drawer";
import { FileUpload } from "./FileUpload";
import { FormItem } from "./FormItem";
import { Input } from "./Input";
import { Modal } from "./Modal";
import { MoneyField } from "./MoneyField";
import { Pagination } from "./Pagination";
import { Radio, RadioGroup } from "./Radio";
import { ReasonField } from "./ReasonField";
import { RefundQuote } from "./RefundQuote";
import { Select } from "./Select";
import { Spin } from "./Spin";
import { Stepper } from "./Stepper";
import { Table } from "./Table";
import { Tabs } from "./Tabs";
import { Textarea } from "./Textarea";
import { ToastProvider, toast } from "./ToastProvider";

const noop = vi.fn();
const options = [
  { value: "cod", label: "Thanh toán khi nhận hàng" },
  { value: "card", label: "Thẻ", description: "Thẻ quốc tế" },
  { value: "bank", label: "Chuyển khoản", disabled: true },
];
const columns = [
  { key: "name", title: "Tên", dataIndex: "name" as const, sticky: true },
  { key: "price", title: "Giá", align: "right" as const, render: () => "1đ" },
];
const rows = [{ name: "Áo" }, { name: "Quần" }];
const table = { caption: "Sản phẩm", columns, rowKey: "name" as const };
const tabs = [
  { id: "all", label: "Tất cả", badge: 12, content: <p>Mọi đơn</p> },
  { id: "new", label: "Mới", badge: 3, content: <p>Đơn mới</p> },
  { id: "done", label: "Xong", disabled: true },
];
const steps = [
  { id: 1, title: "Giỏ hàng", status: "complete" as const, href: "/cart" },
  { id: 2, title: "Thanh toán", status: "current" as const },
  { id: 3, title: "Xong", status: "upcoming" as const },
];

const states: Record<string, ReactElement> = {
  "FormItem with an error": (
    <FormItem label="Lý do" required status="error" help="Nhập lý do.">
      <textarea />
    </FormItem>
  ),
  "FormItem around a radio group with an error": (
    <FormItem label="Vận chuyển" group status="error" help="Chọn một mục.">
      <RadioGroup options={options} value="cod" onChange={noop} />
    </FormItem>
  ),
  "Input with an error": <Input label="Tên" error="Nhập tên." required />,
  "Textarea with an error": (
    <Textarea label="Ghi chú" limit={500} error="Nhập ghi chú." required />
  ),
  "MoneyField with an error": (
    <MoneyField label="Số tiền" defaultValue={1500} error="Quá số dư." />
  ),
  "FileUpload with a stored file and an error": (
    <FileUpload
      label="Ảnh"
      maxBytes={1024 * 1024}
      upload={async () => "k"}
      defaultFiles={[{ key: "k", name: "a.png", previewUrl: "/a.png" }]}
      error="Chọn ảnh."
      required
    />
  ),
  "ReasonField with errors": (
    <ReasonField
      codes={[{ value: "OTHER", label: "Khác" }]}
      value={{ code: "OTHER", note: "" }}
      error="Chọn lý do."
      noteError="Nhập ghi chú."
    />
  ),
  "Input disabled": <Input label="Tên" helperText="Tên shop" disabled />,
  "Select with an error": (
    <Select label="Ngân hàng" options={options} error="Chọn ngân hàng." />
  ),
  "Select disabled": <Select label="Ngân hàng" options={options} disabled />,
  "Checkbox disabled": <Checkbox label="Chọn tất cả" disabled />,
  "Radio alone": <Radio label="Nhà riêng" name="type" />,
  "RadioGroup with a legend": (
    <RadioGroup legend="Thanh toán" options={options} defaultValue="card" />
  ),
  "RadioGroup disabled": (
    <RadioGroup legend="Thanh toán" options={options} disabled />
  ),
  "Modal open": (
    <Modal
      isOpen
      onClose={noop}
      title="Rút tiền"
      description="Số dư 1đ"
      footer={<Button isLoading>Xác nhận</Button>}
    >
      <Input label="Số tiền" />
    </Modal>
  ),
  "ConfirmDialog open": (
    <ConfirmDialog
      isOpen
      onClose={noop}
      title="Khóa tài khoản?"
      consequence="Người này không đăng nhập được nữa."
      facts={[{ label: "Tài khoản", value: "Shop A" }]}
      confirmText="Khóa tài khoản"
      tone="danger"
      onConfirm={async () => ({ ok: true })}
    />
  ),
  RefundQuote: (
    <RefundQuote quote={{ money: 1000, xu: 0, shipping: 500, channel: 1 }} />
  ),
  "Modal open without a description": (
    <Modal isOpen onClose={noop} title="Rút tiền">
      <p>Nội dung</p>
    </Modal>
  ),
  "Drawer open": (
    <Drawer isOpen onClose={noop} title="Bộ lọc" footer={<Button>Lọc</Button>}>
      <Checkbox label="Còn hàng" />
    </Drawer>
  ),
  "Drawer open without a title": (
    <Drawer isOpen onClose={noop}>
      <p>Nội dung</p>
    </Drawer>
  ),
  "Table with rows": <Table {...table} dataSource={rows} />,
  "Table empty": <Table {...table} dataSource={[]} />,
  "Table loading": <Table {...table} dataSource={[]} loading />,
  "Table with an error": (
    <Table {...table} dataSource={[]} error="Không tải được." onRetry={noop} />
  ),
  "Tabs with badges and panels": <Tabs items={tabs} />,
  "Tabs as links": (
    <Tabs
      items={tabs.map(({ content, ...tab }) => tab)}
      activeId="new"
      label="Trạng thái đơn"
      hrefFor={(id) => `?status=${id}`}
    />
  ),
  Stepper: <Stepper steps={steps} label="Các bước" />,
  "Pagination in the middle": (
    <Pagination
      current={5}
      total={100}
      hrefFor={(page: number) => `?page=${page}`}
    />
  ),
  "Pagination on the first page": (
    <Pagination
      current={1}
      total={20}
      hrefFor={(page: number) => `?page=${page}`}
    />
  ),
  "Spin around content": (
    <Spin spinning>
      <p>Nội dung</p>
    </Spin>
  ),
  "Alert closable with an action": (
    <Alert
      type="error"
      title="Lỗi"
      description="Không lưu được."
      closable
      action={<Button size="sm">Thử lại</Button>}
    />
  ),
};

describe("Vietnamese adapters", () => {
  it.each(Object.entries(states))(
    "%s has no axe violations",
    async (_state, element) => {
      const { baseElement } = render(element);
      expect(await violations(baseElement)).toEqual([]);
    },
  );

  it("ToastProvider with an open toast has no axe violations", async () => {
    const { baseElement } = render(
      <ToastProvider>
        <p>Trang</p>
      </ToastProvider>,
    );
    act(() => toast.error("Không lưu được."));
    expect(await screen.findByText("Không lưu được.")).toBeInTheDocument();
    expect(await violations(baseElement)).toEqual([]);
  });

  it("a control without a name is reported", async () => {
    const { baseElement } = render(
      <FormItem>
        <textarea />
      </FormItem>,
    );
    expect(await violations(baseElement)).toEqual([
      expect.stringMatching(/^label: <textarea/),
    ]);
  });
});

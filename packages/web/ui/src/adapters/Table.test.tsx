import { render, screen, within } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { components } from "@fe-platform/tokens";
import preset from "@fe-platform/tokens/preset";
import postcss from "postcss";
import tailwind, { type Config } from "tailwindcss";

import { setupUser } from "@fe-platform/config/test-user";
import { Table, type TableColumn } from "./Table";

interface Row {
  id: string;
  name: string;
  qty: number;
}
const columns: TableColumn<Row>[] = [
  { key: "name", title: "Tên", dataIndex: "name" },
  { key: "qty", title: "SL", dataIndex: "qty", align: "right" },
  {
    key: "act",
    title: "Thao tác",
    render: (r) => <a href={`/p/${r.id}`}>Sửa {r.name}</a>,
  },
];
const data: Row[] = [
  { id: "a", name: "Áo", qty: 2 },
  { id: "b", name: "Quần", qty: 5 },
];

describe("Table", () => {
  it("renders headers, rows, field values and custom cells", () => {
    render(
      <Table
        columns={columns}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    expect(screen.getByRole("table", { name: "Sản phẩm" })).toBeInTheDocument();
    expect(
      screen.getAllByRole("columnheader").map((h) => h.textContent),
    ).toEqual(["Tên", "SL", "Thao tác"]);
    expect(screen.getAllByRole("row")).toHaveLength(3);
    expect(screen.getByRole("link", { name: "Sửa Quần" })).toHaveAttribute(
      "href",
      "/p/b",
    );
  });

  it("an empty table shows the headers and an Empty block, not a blank area", () => {
    render(
      <Table
        columns={columns}
        dataSource={[]}
        rowKey="id"
        emptyText="Chưa có sản phẩm"
        caption="Sản phẩm"
      />,
    );
    expect(screen.getAllByRole("columnheader")).toHaveLength(3);
    expect(screen.getByText("Chưa có sản phẩm")).toBeInTheDocument();
  });

  it("falls back to the default Empty text", () => {
    render(
      <Table
        caption="Sản phẩm"
        columns={columns}
        dataSource={[]}
        rowKey="id"
      />,
    );
    expect(screen.getByText("Không có dữ liệu")).toBeInTheDocument();
  });

  it("loading renders skeleton rows with the same headers and marks the table busy", () => {
    render(
      <Table
        columns={columns}
        dataSource={data}
        rowKey="id"
        loading
        loadingRows={3}
        caption="Sản phẩm"
      />,
    );
    expect(screen.getByRole("table")).toHaveAttribute("aria-busy", "true");
    expect(screen.getAllByRole("columnheader")).toHaveLength(3);
    expect(screen.queryByText("Áo")).toBeNull();
    // header + 3 skeleton rows
    expect(screen.getAllByRole("row")).toHaveLength(4);
  });

  it("error shows an inline alert with a working retry", async () => {
    const user = setupUser();
    const onRetry = vi.fn();
    render(
      <Table
        columns={columns}
        dataSource={data}
        rowKey="id"
        error="Không tải được"
        onRetry={onRetry}
        caption="Sản phẩm"
      />,
    );
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Không tải được");
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("rowKey may be a function and the table is server-renderable", () => {
    const html = renderToStaticMarkup(
      <Table
        columns={columns}
        dataSource={data}
        rowKey={(r) => `row-${r.id}`}
        caption="Sản phẩm"
      />,
    );
    expect(html).toContain("Quần");
  });

  it("rowProps puts a data-testid on each data row", () => {
    render(
      <Table
        columns={columns}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
        rowProps={(r) => ({ "data-testid": `row-${r.id}` })}
      />,
    );
    expect(
      within(screen.getByTestId("row-b")).getByText("Quần"),
    ).toBeInTheDocument();
  });

  it("a stacked row labels its cells and ends with the action", () => {
    const stacked = columns.map((c) =>
      c.key === "act" ? { ...c, action: true } : c,
    );
    const { rerender } = render(
      <Table
        stack
        columns={stacked}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    const [name, qty, action] = within(
      screen.getAllByRole("row")[1] as HTMLElement,
    ).getAllByRole("cell");
    expect(name).toHaveTextContent("TênÁo");
    expect(qty).toHaveTextContent("SL2");
    expect(within(name as HTMLElement).getByText("Tên")).toHaveClass(
      "md:hidden",
    );
    expect(name).toHaveClass("max-md:flex");
    expect(action).toHaveTextContent(/^Sửa Áo$/);
    expect(action).toHaveClass("max-md:order-last", "max-md:w-full");

    rerender(
      <Table
        columns={stacked}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    expect(screen.getAllByText("Tên")).toHaveLength(1);
    expect(screen.getAllByRole("cell")[0]).not.toHaveClass("max-md:flex");
  });

  it.each([
    ["marked as the action", { key: "act", action: true }],
    ["with the key actions", { key: "actions" }],
  ])("a column %s stays at the right edge of a wide screen", (_, mark) => {
    render(
      <Table
        columns={columns.map((c) => (c.key === "act" ? { ...c, ...mark } : c))}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    const head = screen.getAllByRole("columnheader").at(-1);
    const cell = within(
      screen.getAllByRole("row")[1] as HTMLElement,
    ).getAllByRole("cell");
    for (const el of [head, cell.at(-1)])
      expect(el).toHaveClass(
        "lg:sticky",
        "lg:right-0",
        "lg:bg-surface-card",
        "lg:before:border-l",
      );
    expect(cell[0]).not.toHaveClass("lg:sticky");
  });

  const stackedColumns = columns.map((c) =>
    c.key === "act" ? { ...c, action: true } : c,
  );

  it.each([
    ["loading", { loading: true, loadingRows: 2 }],
    ["empty", { dataSource: [] }],
    ["error", { error: "Không tải được" }],
  ])("a stacked %s state fills the width", (state, props) => {
    render(
      <Table
        stack
        columns={stackedColumns}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
        {...props}
      />,
    );
    const row = screen.getAllByRole("row")[1] as HTMLElement;
    const cell = within(row).getAllByRole("cell")[0] as HTMLElement;
    if (state === "loading") {
      expect(row).toHaveClass(...components.table.stack.row.split(" "));
      expect(cell).toHaveClass(...components.table.stack.cell.split(" "));
    } else {
      expect(row).toHaveClass("max-md:block");
      expect(cell).toHaveClass("max-md:block");
    }
  });

  it("a stacked table shows every column, in the head and in the rows", async () => {
    const hidden: Record<string, "sm" | "md"> = { name: "sm", qty: "md" };
    const { container } = render(
      <Table
        stack
        columns={stackedColumns.map((c) => ({
          ...c,
          hideBelow: hidden[c.key],
        }))}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    const raw = [...container.querySelectorAll("th, td")]
      .map((cell) => cell.className)
      .join(" ");
    const { css } = await postcss([
      tailwind({
        presets: [preset as unknown as Config],
        content: [{ raw, extension: "html" }],
        corePlugins: { preflight: false },
      }),
    ]).process("@tailwind utilities;", { from: undefined });
    expect(css).toContain("display: flex");
    expect(css).not.toContain("display: none");
  });

  it("a stacked table states its roles, because its display changes", () => {
    const { container } = render(
      <Table
        stack
        columns={stackedColumns}
        dataSource={data}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    const roles = (selector: string) =>
      new Set(
        [...container.querySelectorAll(selector)].map((element) =>
          element.getAttribute("role"),
        ),
      );
    expect(roles("table")).toEqual(new Set(["table"]));
    expect(roles("thead, tbody")).toEqual(new Set(["rowgroup"]));
    expect(roles("tr")).toEqual(new Set(["row"]));
    expect(roles("th")).toEqual(new Set(["columnheader"]));
    expect(roles("td")).toEqual(new Set(["cell"]));
  });

  it("a stacked row leaves out the cell that has nothing to show", () => {
    const { container } = render(
      <Table
        stack
        columns={[
          { key: "select", title: "Chọn", render: () => null },
          { key: "name", title: "Tên", render: () => "Áo" },
          { key: "actions", title: "Thao tác", render: () => false },
        ]}
        dataSource={[{ id: "1" }]}
        rowKey="id"
        caption="Sản phẩm"
      />,
    );
    const [select, name, actions] = [...container.querySelectorAll("td")];
    expect(select.className).toContain("max-md:hidden");
    expect(select.className).not.toContain("max-md:flex");
    expect(actions.className).toContain("max-md:hidden");
    expect(actions.className).not.toContain("max-md:flex");
    expect(name.className).not.toContain("max-md:hidden");
  });
});

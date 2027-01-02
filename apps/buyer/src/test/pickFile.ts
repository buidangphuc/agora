import { fireEvent } from "@testing-library/react";

export function pickPng(input: Element) {
  URL.createObjectURL = () => "blob:a";
  URL.revokeObjectURL = () => {};
  fireEvent.change(input, {
    target: { files: [new File(["abc"], "a.png", { type: "image/png" })] },
  });
}

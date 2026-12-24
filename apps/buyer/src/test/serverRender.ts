import { Writable } from "node:stream";
import type { ReactNode } from "react";
import { renderToPipeableStream } from "react-dom/server";

function collector() {
  let html = "";
  const sink = new Writable({
    write(chunk, _encoding, callback) {
      html += chunk.toString();
      callback();
    },
  });
  return { sink, html: () => html };
}

function parse(html: string): HTMLElement {
  const root = document.createElement("div");
  root.innerHTML = html;
  document.body.replaceChildren(root);
  return root;
}

export function renderShell(node: ReactNode): Promise<HTMLElement> {
  return new Promise((resolve, reject) => {
    const { sink, html } = collector();
    const stream = renderToPipeableStream(node, {
      progressiveChunkSize: Number.POSITIVE_INFINITY,
      onShellReady() {
        stream.pipe(sink);
        resolve(parse(html()));
        stream.abort();
      },
      onShellError: reject,
      onError() {},
    });
  });
}

export function renderComplete(node: ReactNode): Promise<HTMLElement> {
  return new Promise((resolve, reject) => {
    const { sink, html } = collector();
    sink.on("finish", () => resolve(parse(html())));
    const stream = renderToPipeableStream(node, {
      progressiveChunkSize: Number.POSITIVE_INFINITY,
      onAllReady() {
        stream.pipe(sink);
      },
      onShellError: reject,
      onError: reject,
    });
  });
}

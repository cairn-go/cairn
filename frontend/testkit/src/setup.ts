// Vitest runs this before each test file of a React package.
import { Blob, File } from "node:buffer";
import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll } from "vitest";
import { server } from "./server.ts";

// Vitest 5.1.2 cannot send the files of jsdom 31, whose internals it looks for in
// vain, so tests have those of Node. An assignment would give them to jsdom too, and
// Vitest would then take them for its own.
Object.defineProperties(globalThis, { Blob: { value: Blob }, File: { value: File } });

// jsdom has no media queries. The window is a wide one, unless the test says otherwise.
window.matchMedia = (media) =>
  Object.assign(new EventTarget(), {
    media,
    matches: false,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
  });

// jsdom has no layout, and the router restores the scroll position.
window.scrollTo = () => undefined;
Element.prototype.scrollIntoView = () => undefined;

// jsdom gives no address to a file, which an image shows before it is sent.
URL.createObjectURL = () => "blob:preview";
URL.revokeObjectURL = () => undefined;

// A call that no handler answers is a mistake of the test.
beforeAll(() => {
  server.listen({ onUnhandledFrame: "error" });
});
afterEach(() => {
  cleanup();
  server.resetHandlers();
});
afterAll(() => {
  server.close();
});

// jsdom has no layout. Radix observes the size of its checkboxes, which never
// changes here.
class NoResizeObserver implements ResizeObserver {
  observe(): void {
    // Nothing to observe.
  }
  unobserve(): void {
    // Nothing was observed.
  }
  disconnect(): void {
    // Nothing was observed.
  }
}
globalThis.ResizeObserver = NoResizeObserver;

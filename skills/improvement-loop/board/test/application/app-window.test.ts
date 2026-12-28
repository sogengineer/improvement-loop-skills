// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from "vitest";
import { embedded } from "@/infrastructure/app-window";

afterEach(() => {
  document.head.replaceChildren();
});

describe("アプリの窓の中かどうか", () => {
  it("meta の中身が app のときだけ真", () => {
    expect(embedded()).toBe(false);
    for (const [content, want] of [
      ["app", true],
      ["browser", false],
      ["", false],
    ] as const) {
      document.head.innerHTML = `<meta name="loop-board-host" content="${content}">`;
      expect(embedded()).toBe(want);
    }
  });
});

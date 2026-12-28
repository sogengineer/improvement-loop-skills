// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { browserLocation } from "@/infrastructure/browser-location";

afterEach(() => {
  document.body.replaceChildren();
});

/** Esc を押して、聞き手が呼ばれた回数を返す */
function pressed(at: Element, init: KeyboardEventInit): number {
  let count = 0;
  const off = browserLocation.onEscape(() => (count += 1));
  at.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, ...init }));
  off();
  at.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, ...init }));
  return count;
}

describe("URL と Esc の口", () => {
  it("画面が隠れているかは、ブラウザの表示の様子で答える", () => {
    const state = vi.spyOn(document, "visibilityState", "get");
    state.mockReturnValue("hidden");
    expect(browserLocation.visible()).toBe(false);
    state.mockReturnValue("visible");
    expect(browserLocation.visible()).toBe(true);
    state.mockRestore();
  });

  it("Esc だけを伝え、外した後は伝えない。確認の窓の中と変換中の Esc は伝えない", () => {
    const inside = document.createElement("button");
    const confirm = document.createElement("div");
    confirm.setAttribute("role", "alertdialog");
    confirm.append(inside);
    document.body.append(confirm);
    expect(pressed(document.body, { key: "Escape" })).toBe(1);
    expect(pressed(document.body, { key: "Enter" })).toBe(0);
    expect(pressed(inside, { key: "Escape" })).toBe(0);
    expect(pressed(document.body, { key: "Escape", isComposing: true })).toBe(0);
  });
});

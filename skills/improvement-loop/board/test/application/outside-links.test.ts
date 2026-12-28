// @vitest-environment happy-dom
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { followOutsideLinks } from "@/infrastructure/outside-links";

const URL_OUT = "https://example.com/pull/1";
const offs: (() => void)[] = [];

beforeEach(() => {
  vi.stubGlobal("reportError", vi.fn());
});

afterEach(() => {
  for (const off of offs.splice(0)) {
    off();
  }
  vi.unstubAllGlobals();
  document.head.replaceChildren();
  document.body.replaceChildren();
});

/** リンクを1つ置き、口を結ぶ。返りは押す先と、口に渡った行き先 */
function setup(inApp: boolean, href = URL_OUT, target: string | null = "_blank") {
  document.head.innerHTML = inApp ? '<meta name="loop-board-host" content="app">' : "";
  const link = document.createElement("a");
  link.setAttribute("href", href);
  if (target !== null) {
    link.setAttribute("target", target);
  }
  const child = document.createElement("span");
  child.textContent = "#1";
  link.append(child);
  document.body.append(link);
  const open = vi.fn<(url: string) => Promise<void>>(() => Promise.resolve());
  offs.push(followOutsideLinks(open));
  return { link, child, open };
}

/** 押しを1つ起こし、既定の動きが止められたかを返す */
function press(at: Element, type: "click" | "auxclick", init: MouseEventInit = {}): boolean {
  const event = new MouseEvent(type, { bubbles: true, cancelable: true, ...init });
  at.dispatchEvent(event);
  return event.defaultPrevented;
}

const PRESSES = [
  ["左の1回押し", "click", {}],
  ["⌘ を押しながら", "click", { metaKey: true }],
  ["中ボタン", "auxclick", { button: 1 }],
] as const;

describe("アプリの窓の外へ出るリンク", () => {
  for (const [name, type, init] of PRESSES) {
    it(`${name}は、アプリの中では止めて口に渡し、ブラウザでは触らない`, () => {
      for (const inApp of [true, false]) {
        for (const at of ["link", "child"] as const) {
          const made = setup(inApp);
          expect(press(made[at], type, init)).toBe(inApp);
          expect(made.open.mock.calls).toEqual(inApp ? [[URL_OUT]] : []);
          offs.pop()?.();
          document.body.replaceChildren();
        }
      }
    });
  }

  it("キーボードの Enter は、アプリの中では口に渡し、ブラウザでは触らない", async () => {
    for (const inApp of [true, false]) {
      const { link, open } = setup(inApp);
      link.focus();
      await userEvent.keyboard("{Enter}");
      expect(open.mock.calls).toEqual(inApp ? [[URL_OUT]] : []);
      offs.pop()?.();
      document.body.replaceChildren();
    }
  });

  it("http も渡す", () => {
    const { link, open } = setup(true, "http://example.com/x");
    expect(press(link, "click")).toBe(true);
    expect(open.mock.calls).toEqual([["http://example.com/x"]]);
  });

  it("右ボタンの押しは触らない", () => {
    const { link, open } = setup(true);
    expect(press(link, "auxclick", { button: 2 })).toBe(false);
    expect(open).not.toHaveBeenCalled();
  });

  it.each([
    ["target 無し", URL_OUT, null],
    ["target が _self", URL_OUT, "_self"],
    ["mailto:", "mailto:a@example.com", "_blank"],
    ["javascript:", "javascript:void 0", "_blank"],
  ])("%s は触らない", (_, href, target) => {
    const { link, open } = setup(true, href, target);
    for (const [, type, init] of PRESSES) {
      expect(press(link, type, init)).toBe(false);
    }
    expect(open).not.toHaveBeenCalled();
  });

  it("リンクでない所の押しは触らない", () => {
    const { open } = setup(true);
    expect(press(document.body, "click")).toBe(false);
    expect(open).not.toHaveBeenCalled();
  });

  it("既定の動きがもう止められている押しには触らない", () => {
    const { link, open } = setup(true);
    link.addEventListener("click", (e) => {
      e.preventDefault();
    });
    press(link, "click");
    expect(open).not.toHaveBeenCalled();
  });

  it("口が拒否したら、窓を開き直さず、エラーを知らせるだけにする", async () => {
    const reported = vi.fn();
    const opened = vi.fn();
    vi.stubGlobal("reportError", reported);
    vi.spyOn(window, "open").mockImplementation(opened);
    const { link, open } = setup(true);
    const failure = new Error("x");
    open.mockImplementation(() => Promise.reject(failure));
    press(link, "click");
    await vi.waitFor(() => {
      expect(reported).toHaveBeenCalledWith(failure);
    });
    expect(opened).not.toHaveBeenCalled();
    vi.restoreAllMocks();
  });
});

// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { browserNotifier } from "@/infrastructure/browser-notifier";

type Options = { body: string; tag: string };

/** 通知の口の偽。作られた通知を残し、許可の問いの結果で permission を替える */
function stubNotification(permission: string, request: () => Promise<string> = () => Promise.resolve(permission)) {
  const made: FakeNote[] = [];
  class FakeNote {
    static permission = permission;
    static requestPermission(): Promise<string> {
      return request().then((next) => {
        FakeNote.permission = next;
        return next;
      });
    }
    readonly options: Options;
    readonly title: string;
    onclick: (() => void) | null = null;
    onclose: (() => void) | null = null;
    readonly close = vi.fn();
    constructor(title: string, options: Options) {
      this.title = title;
      this.options = options;
      made.push(this);
    }
  }
  vi.stubGlobal("Notification", FakeNote);
  return made;
}

afterEach(() => {
  vi.unstubAllGlobals();
  document.head.replaceChildren();
});

describe("ブラウザの通知の口", () => {
  it("Notification が無ければ unsupported で、許可を求めても落ちない", async () => {
    expect(browserNotifier.permission()).toBe("unsupported");
    await expect(browserNotifier.request()).resolves.toBe("unsupported");
    browserNotifier.show({ title: "t", body: "b", tag: "x" }, () => undefined);
  });

  it("許可の状態をそのまま返し、許可の問いの結果を返す", async () => {
    stubNotification("default", () => Promise.resolve("granted"));
    expect(browserNotifier.permission()).toBe("default");
    await expect(browserNotifier.request()).resolves.toBe("granted");
    expect(browserNotifier.permission()).toBe("granted");
  });

  it("許可の問いが投げても今の状態を返す", async () => {
    stubNotification("default", () => Promise.reject(new Error("x")));
    await expect(browserNotifier.request()).resolves.toBe("default");
  });

  it("許可が granted 以外のときは通知を作らない", () => {
    for (const permission of ["default", "denied"]) {
      const made = stubNotification(permission);
      browserNotifier.show({ title: "t", body: "b", tag: "x" }, () => undefined);
      expect(made).toHaveLength(0);
    }
  });

  it("通知はアイコンなしで作り、押すと窓を前に出して行き先を開いて閉じる", () => {
    const made = stubNotification("granted");
    const focus = vi.fn();
    vi.stubGlobal("window", { focus });
    const opened: string[] = [];
    browserNotifier.show({ title: "題", body: "本文", tag: "t1" }, () => opened.push("open"));
    expect(made).toHaveLength(1);
    expect(made[0]?.title).toBe("題");
    expect(made[0]?.options).toEqual({ body: "本文", tag: "t1" });
    made[0]?.onclick?.();
    expect(focus).toHaveBeenCalledTimes(1);
    expect(opened).toEqual(["open"]);
    expect(made[0]?.close).toHaveBeenCalledTimes(1);
    made[0]?.onclose?.();
  });

  it("アプリの中では許可があっても unsupported で、許可を問わず、通知を作らない", async () => {
    const ask = vi.fn(() => Promise.resolve("granted"));
    const made = stubNotification("granted", ask);
    document.head.innerHTML = '<meta name="loop-board-host" content="app">';
    expect(browserNotifier.permission()).toBe("unsupported");
    await expect(browserNotifier.request()).resolves.toBe("unsupported");
    browserNotifier.show({ title: "t", body: "b", tag: "x" }, () => undefined);
    expect(ask).not.toHaveBeenCalled();
    expect(made).toHaveLength(0);
  });

  it("通知を作るときに投げても何もせず落ちない", () => {
    class Throwing {
      static permission = "granted";
      constructor() {
        throw new Error("x");
      }
    }
    vi.stubGlobal("Notification", Throwing);
    expect(() => {
      browserNotifier.show({ title: "t", body: "b", tag: "x" }, () => undefined);
    }).not.toThrow();
  });
});

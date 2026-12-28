import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { formatRoute, type Scope } from "@/domain/route";
import { boardOf, boardWith, loopOf, loopWith, runnerWith, themeOf, unreadableOf } from "../support/boards";
import { fakePrefs } from "../support/fakes";
import { button, drawerIn, liveBoard } from "../support/live-board";
import { lightsIn, renderBoard } from "../support/render-board";

afterEach(cleanup);

const board = boardOf("scene2");
const main = loopOf("scene2");
const ALL: Scope = { kind: "all" };
const PROJECT: Scope = { kind: "project", id: main.project.id };
const LOOP: Scope = { kind: "loop", key: main.key };
const hrefOf = (scope: Scope): string => formatRoute({ scope, item: null });
const nav = (): HTMLElement => screen.getByRole("navigation", { name: "プロジェクトとループ" });
const row = (scope: Scope): HTMLElement => {
  const found = [...nav().querySelectorAll<HTMLElement>("a")].find((a) => a.getAttribute("href") === hrefOf(scope));
  if (found === undefined) {
    throw new Error(`一覧に ${hrefOf(scope)} が無い`);
  }
  return found;
};
const cards = (): number => document.querySelectorAll(".lb-card").length;
const title = (): HTMLElement => screen.getByRole("heading", { level: 1 });
const expanded = (name: string | RegExp): string | null => button(name).getAttribute("aria-expanded");
const attention = (): string => document.querySelector(".lb-attention-count")?.textContent ?? "";
const ready = (): Promise<void> => waitFor(() => expect(cards()).toBeGreaterThan(0));

describe("見る範囲を選ぶ", () => {
  it("範囲を替えると、題・カード・対応待ちの件数・選んだ印が替わる", async () => {
    const run = liveBoard([board]);
    await ready();
    expect([title().textContent, attention(), cards()]).toEqual(["すべてのプロジェクト", "あなたの対応待ち 4件", 10]);
    expect(row(ALL).getAttribute("aria-current")).toBe("page");
    run.urlHash.change(hrefOf(LOOP));
    await waitFor(() => expect(title().textContent).toBe("字の読み取りを良くする"));
    expect([attention(), cards()]).toEqual(["あなたの対応待ち 3件", 8]);
    expect(row(LOOP).getAttribute("aria-current")).toBe("page");
    expect(row(ALL).getAttribute("aria-current")).toBeNull();
  });

  it("出せるループが無い範囲は、一覧と頭の行を残して知らせだけを出す", () => {
    const lost = unreadableOf("lost");
    for (const [on, scope, note] of [
      [boardWith(), ALL, "ループがまだありません"],
      [board, { kind: "loop", key: "nope" }, "ここには何もありません"],
      [boardWith(main, lost), { kind: "loop", key: "lost" }, "このループの記録を読めません"],
    ] as const) {
      const { container } = renderBoard(on, { scope });
      expect(container.querySelector(".lb-scope-notice")?.textContent).toContain(note);
      expect(nav()).toBeDefined();
      expect(title()).toBeDefined();
      expect(container.querySelector(".lb-kanban")).toBeNull();
      cleanup();
    }
  });
});

describe("左の一覧の開閉", () => {
  it("プロジェクトを閉じると中のループを隠して「対応 n」を出し、端末に控える", async () => {
    const prefs = fakePrefs();
    const run = liveBoard([board], null, "recorded", true, prefs);
    await ready();
    expect(row(PROJECT).textContent).toBe("おうちアプリ");
    await run.user.click(button("おうちアプリ を閉じる"));
    expect(expanded("おうちアプリ を開く")).toBe("false");
    expect(row(PROJECT).textContent).toBe("おうちアプリ対応 4");
    expect(() => row(LOOP)).toThrow();
    expect(prefs.readClosed()).toEqual([main.project.id]);
    cleanup();
    liveBoard([board], null, "recorded", true, prefs);
    await ready();
    expect(expanded("おうちアプリ を開く")).toBe("false");
  });

  it("前のループは初め閉じていて、選んでいるループが中にあるときだけ開いて始める", () => {
    renderBoard(board);
    expect(expanded(/^前のループ 1/)).toBe("false");
    cleanup();
    renderBoard(board, { scope: { kind: "loop", key: "c1d2e3f4a5b6" } });
    expect(expanded(/^前のループ 1/)).toBe("true");
  });

  it("狭い幅の一覧は、開いて別の範囲を選ぶと閉じ、題へ焦点が移る", async () => {
    const run = liveBoard([board]);
    await ready();
    const toggle = (): HTMLElement => button(/プロジェクトとループ$/);
    expect(toggle().getAttribute("aria-expanded")).toBe("false");
    await run.user.click(toggle());
    expect(toggle().getAttribute("aria-expanded")).toBe("true");
    await run.user.click(row(LOOP));
    run.urlHash.change(hrefOf(LOOP));
    await waitFor(() => expect(toggle().getAttribute("aria-expanded")).toBe("false"));
    expect(document.activeElement).toBe(title());
    expect(title().textContent).toBe("字の読み取りを良くする");
  });

  it("狭い幅の一覧で今と同じ範囲を選んでも閉じ、ボタンで閉じたときは焦点を動かさない", async () => {
    const run = liveBoard([board]);
    await ready();
    const toggle = (): HTMLElement => button(/プロジェクトとループ$/);
    await run.user.click(toggle());
    await run.user.click(row(ALL));
    expect(toggle().getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(title());
    await run.user.click(toggle());
    await run.user.click(toggle());
    expect(document.activeElement).toBe(toggle());
  });
});

describe("あなたの対応待ちの行", () => {
  it("「開いて答える」で先頭の問いを開き、閉じると焦点がそのカードへ戻る", async () => {
    const run = liveBoard([board]);
    await ready();
    const link = screen.getByRole("link", { name: "開いて答える" });
    const href = link.getAttribute("href") ?? "";
    run.urlHash.change(href);
    await waitFor(() => expect(drawerIn(run.container)).not.toBeNull());
    expect(button("もう一度試す")).toBeDefined();
    await run.user.click(button("閉じる"));
    await waitFor(() => expect(document.activeElement?.closest(".lb-card")).not.toBeNull());
    expect(document.activeElement?.getAttribute("href")).toBe(href);
  });

  it("対応待ちが無ければ出さない", () => {
    const { container } = renderBoard(boardOf("scene1"));
    expect(container.querySelector(".lb-attention")).toBeNull();
  });

  it("再開しか無いときは、どのループかを添えて主のボタンにし、そのループへ送る", async () => {
    const stopped = loopWith(runnerWith(loopOf("scene1"), { state: "halted", canResume: true }), {
      key: "stopped",
      name: "止まったループ",
      turns: 1,
    });
    const run = liveBoard([boardWith(loopOf("scene1"), stopped)]);
    await ready();
    expect(document.querySelector(".lb-attention")?.textContent).toContain("止まったループ");
    expect(screen.queryByRole("link", { name: "開いて答える" })).toBeNull();
    await run.user.click(button("ループを再開する"));
    expect(run.answers.sent).toEqual([{ loop: "stopped", request: { kind: "restart" } }]);
  });
});

describe("ループをまたぐ取り違え", () => {
  it("同じレーンの名を持つ別のループの問いは、開いたループへ送り、もう片方の様子は変わらない", async () => {
    const twin = loopWith(main, { key: "twin", name: "双子のループ" });
    const asking = themeOf(main, "asking");
    const run = liveBoard([boardWith(main, twin)], { loop: "twin", lane: asking.lane });
    await waitFor(() => expect(drawerIn(run.container)?.textContent).toContain("双子のループ"));
    await run.user.click(await screen.findByRole("button", { name: "選んだ答えを送る" }));
    await waitFor(() => expect(drawerIn(run.container)?.textContent).toContain("受け付けました"));
    expect(run.answers.sent.map((s) => s.loop)).toEqual(["twin"]);
    const stateOf = (loop: string): string | undefined => {
      const href = formatRoute({ scope: ALL, item: { loop, lane: asking.lane } });
      const link = [...document.querySelectorAll(".lb-card a")].find((a) => a.getAttribute("href") === href);
      return link?.closest(".lb-card")?.querySelector(".lb-chips")?.textContent ?? undefined;
    };
    expect(stateOf("twin")).toContain("受け付けた");
    expect(stateOf(main.key)).toContain("答えを選ぶ");
  });

  it("2つのループが動いていても、回る光は1つ", () => {
    for (const scope of [ALL, PROJECT, LOOP]) {
      const { container } = renderBoard(board, { scope });
      expect(lightsIn(container)).toBe(1);
      cleanup();
    }
  });
});

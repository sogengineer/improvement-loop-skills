import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Board, Theme } from "@/contract/loop-board.types";
import { formatRoute, type Item } from "@/domain/route";
import { VIEW_NAMES } from "@/interface/copy/ui-labels";
import {
  boardWith,
  loopOf,
  loopWith,
  NOW,
  prWith,
  pullsOf,
  pullWith,
  themeOf,
  themePullsWith,
} from "../support/boards";
import { button, liveDone } from "../support/live-board";

afterEach(() => {
  vi.restoreAllMocks();
  cleanup();
});

const base = loopOf("scene2");
const waiting = themeOf(base, "awaiting_merge");
const other = themeOf(base, "asking");
const third = themeOf(base, "escalated");
const merged: Theme = { ...other, state: "merged", endedAt: NOW, prs: [prWith({ number: 77 })] };
const abandoned: Theme = { ...third, state: "abandoned", endedAt: NOW, abandonedWhy: third.title, prs: [] };
const boardHolding = (...themes: readonly Theme[]): Board =>
  boardWith(loopWith(base, { themes: [...themes], past: [] }));
const board = boardHolding(waiting, merged, abandoned);
const itemOf = (theme: Theme): Item => ({ loop: base.key, lane: theme.lane });
const listUrl = formatRoute({ scope: { kind: "all" }, view: "done", item: null });
const urlOf = (theme: Theme): string => formatRoute({ scope: { kind: "all" }, view: "done", item: itemOf(theme) });

const one = (selector: string): HTMLElement => {
  const found = document.querySelector<HTMLElement>(selector);
  if (found === null) {
    throw new Error(`${selector} が無い`);
  }
  return found;
};
const rows = (): readonly HTMLElement[] => [...document.querySelectorAll<HTMLElement>(".lb-done-row")];
const rowOf = (theme: Theme): HTMLElement => {
  const found = rows().find((row) => row.getAttribute("href") === urlOf(theme));
  if (found === undefined) {
    throw new Error(`${theme.lane} の行が無い`);
  }
  return found;
};
const listed = (): Promise<void> => waitFor(() => expect(rows().length).toBeGreaterThan(0));
const paneTitle = (): string | null => document.querySelector(".lb-pull h2")?.textContent ?? null;
const headsOf = (): readonly string[] =>
  [...document.querySelectorAll(".lb-done-list h2")].map((h) => h.textContent ?? "");

/** 1列の幅のまね。CSS が消した側は箱を持たないので、data-show の決まりどおりに箱を返す */
function narrow(): void {
  const boxes = Element.prototype.getClientRects;
  vi.spyOn(Element.prototype, "getClientRects").mockImplementation(function shown(this: Element): DOMRectList {
    const show = this.closest(".lb-done")?.getAttribute("data-show");
    const hidden = this.closest(show === "item" ? ".lb-done-list" : ".lb-pull") !== null;
    return hidden ? document.createRange().getClientRects() : boxes.call(this);
  });
}

describe("画面の切り替え", () => {
  it("2つの画面を行き来でき、いまの画面に aria-current が付く", async () => {
    const run = liveDone(board);
    await listed();
    const nav = within(screen.getByRole("navigation", { name: "画面の切り替え" }));
    expect(nav.getByRole("link", { name: /完了/ }).getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("region", { name: `${VIEW_NAMES.done}の一覧` })).toBe(one(".lb-done-list"));
    const progress = nav.getByRole("link", { name: /進捗/ });
    expect(progress.getAttribute("aria-current")).toBeNull();
    run.urlHash.change(progress.getAttribute("href") ?? "");
    await waitFor(() => expect(document.querySelector(".lb-done")).toBeNull());
    expect(nav.getByRole("link", { name: /進捗/ }).getAttribute("aria-current")).toBe("page");
  });
});

describe("完了の一覧", () => {
  it("まとまりごとに並べ、行は全体が1つのリンクで、選んだ行だけに aria-current が付く", async () => {
    liveDone(board, itemOf(merged));
    await listed();
    expect(headsOf()).toEqual(["マージ待ち", "マージ済み", "打ち切り"]);
    expect(rows().filter((row) => row.querySelector("a, button") !== null)).toEqual([]);
    expect(rows().filter((row) => row.getAttribute("aria-current") === "true")).toEqual([rowOf(merged)]);
    expect(rowOf(merged).textContent).toContain("#77");
  });

  it("題と番号で探せて、変換の途中に読み直しが来ても字が消えない", async () => {
    const run = liveDone(board);
    await listed();
    const field = screen.getByRole<HTMLInputElement>("searchbox", { name: "題や PR の番号で探す" });
    await run.user.type(field, "#77");
    expect(rows()).toEqual([rowOf(merged)]);
    fireEvent.compositionStart(field);
    fireEvent.change(field, { target: { value: "#77かお" } });
    run.poll(board);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(field.value).toBe("#77かお");
    fireEvent.compositionEnd(field, { data: "かお" });
    expect(field.value).toBe("#77かお");
  });

  it("まとまりで絞り、合う物が無ければ知らせ、外すと全部に戻って探す欄へ焦点が移る", async () => {
    const run = liveDone(board);
    await listed();
    await run.user.click(screen.getByRole("radio", { name: "打ち切り" }));
    expect(headsOf()).toEqual(["打ち切り"]);
    const field = screen.getByRole("searchbox");
    await run.user.type(field, "#77");
    expect(screen.getByText("合う要求はありません。")).toBeDefined();
    await run.user.click(button("絞り込みを外す"));
    expect(headsOf()).toEqual(["マージ待ち", "マージ済み", "打ち切り"]);
    expect(document.activeElement).toBe(field);
  });

  it("残りを開くと、そのまとまりの行が全部出る", async () => {
    const many = Array.from({ length: 23 }, (_, i): Theme => ({ ...merged, lane: `m${String(i)}` }));
    const run = liveDone(boardHolding(...many));
    await listed();
    expect(rows().length).toBe(20);
    await run.user.click(within(one(".lb-done-more")).getByRole("button"));
    expect(rows().length).toBe(23);
  });

  it("終わった要求が無ければ、文だけを出して探す欄を出さない", async () => {
    liveDone(boardHolding(other));
    await waitFor(() => expect(screen.getByText(/終わった要求はまだありません/)).toBeDefined());
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(document.querySelector(".lb-pull")).toBeNull();
  });

  it("聞けないリポジトリがあれば、その名を知らせる", async () => {
    liveDone(board, null, { pulls: { kind: "ok", pulls: { ...pullsOf(), unknown: [base.repo.id] } } });
    await waitFor(() =>
      expect(one(".lb-done-unknown").textContent).toContain(
        `GitHub に聞けないリポジトリがあります（${base.repo.name}）`,
      ),
    );
  });
});

describe("一覧と中身の行き来", () => {
  it("要求を選んでいなければ、一覧の一番上の中身を出す", async () => {
    liveDone(board);
    await waitFor(() => expect(paneTitle()).toBe(rows()[0]?.querySelector(".lb-done-title")?.textContent));
    expect(one(".lb-done").dataset["show"]).toBe("list");
  });

  it("2列では、押した行に焦点が残り、中身は先頭へ戻る", async () => {
    const run = liveDone(board, itemOf(waiting));
    await listed();
    const before = paneTitle();
    one(".lb-pull").scrollTop = 300;
    rowOf(merged).focus();
    run.urlHash.change(urlOf(merged));
    await waitFor(() => expect(paneTitle()).not.toBe(before));
    expect(document.activeElement).toBe(rowOf(merged));
    expect(one(".lb-pull").scrollTop).toBe(0);
  });

  it("読み直しでは、送った位置を動かさない", async () => {
    const run = liveDone(board, itemOf(waiting));
    await listed();
    one(".lb-pull").scrollTop = 300;
    run.poll(boardHolding(waiting, merged));
    await waitFor(() => expect(rows().length).toBe(2));
    expect(one(".lb-pull").scrollTop).toBe(300);
  });

  it("1列では、行を押すと中身の題へ、一覧へ戻ると元の行へ焦点が移る", async () => {
    narrow();
    const run = liveDone(board);
    await listed();
    rowOf(merged).focus();
    run.urlHash.change(urlOf(merged));
    await waitFor(() => expect(document.activeElement).toBe(one(".lb-pull h2")));
    const back = screen.getByRole("link", { name: "一覧へ戻る" });
    expect(back.getAttribute("href")).toBe(listUrl);
    back.focus();
    run.urlHash.change(listUrl);
    await waitFor(() => expect(document.activeElement).toBe(rowOf(merged)));
  });

  it("見つからない要求では、そう伝えて一覧へ戻れる", async () => {
    liveDone(board, { loop: base.key, lane: "無い" });
    await listed();
    expect(paneTitle()).toBe("この要求は見つかりません。");
    expect(screen.getByRole("link", { name: "一覧へ戻る" }).getAttribute("href")).toBe(listUrl);
  });
});

describe("GitHub の様子", () => {
  it("聞けないときも、記録の番号と GitHub のボタンを出して知らせる", async () => {
    liveDone(board, itemOf(merged));
    await waitFor(() => expect(screen.getByText("GitHub に聞けません。")).toBeDefined());
    const link = screen.getByRole("link", { name: /^GitHub/ });
    expect(link.getAttribute("href")).toBe("https://github.com/example/ouchi-app/pull/1");
    expect(link.getAttribute("target")).toBe("_blank");
    expect(link.getAttribute("rel")).toContain("noopener");
    expect(one(".lb-pull").textContent).toContain("PR #77");
  });

  it("またがる要求は、PR ごとにボタンと本文を分け、数を合わせる", async () => {
    const both: Theme = {
      ...waiting,
      prs: [
        prWith({ number: 41, url: "https://github.com/example/server/pull/41" }),
        prWith({ number: 266, url: "https://github.com/example/app/pull/266" }),
      ],
    };
    const pulls = themePullsWith(
      { repo: "example/server", number: 41, files: 7, body: "## 配る側" },
      { repo: "example/app", number: 266, files: 4, body: "" },
    );
    liveDone(boardHolding(both), itemOf(both), { themePulls: { kind: "ok", pulls } });
    await waitFor(() => expect(screen.getByRole("heading", { name: "リポジトリごとの PR" })).toBeDefined());
    expect(screen.getAllByRole("link", { name: /^GitHub (server\s#41|app\s#266)/ }).length).toBe(2);
    expect(one(".lb-pull").textContent).toContain("PR 2本");
    expect(one(".lb-pull-facts").textContent).toContain("2つのリポジトリで11ファイル");
    expect(screen.getByRole("heading", { level: 4, name: /^server\s#41$/ })).toBeDefined();
    expect(screen.getByRole("heading", { level: 5, name: "配る側" })).toBeDefined();
    expect(screen.getByText("本文はありません。")).toBeDefined();
  });

  it("一覧の口が古くても、開いた中身がマージ済みなら、行も中身もマージ済みにする", async () => {
    const theme: Theme = { ...waiting, prs: [prWith({ number: 41 })] };
    const list = {
      schema: 2 as const,
      canMerge: false,
      merging: null,
      unknown: [],
      pulls: [pullWith({ loop: base.key, lane: theme.lane, number: 41 })],
    };
    const pulls = themePullsWith({ number: 41, state: "merged", endedAt: NOW });
    liveDone(boardHolding(theme), itemOf(theme), {
      pulls: { kind: "ok", pulls: list },
      themePulls: { kind: "ok", pulls },
    });
    await waitFor(() => expect(headsOf()).toEqual(["マージ済み"]));
    expect(one(".lb-pull").textContent).not.toContain("マージできます");
    expect(rows()[0]?.textContent).not.toContain("マージできます");
  });

  it("検査を GitHub に聞けないときは、そう出す", async () => {
    const theme: Theme = { ...waiting, prs: [prWith({ number: 41 })] };
    const pulls = themePullsWith({ number: 41, checks: "unknown", runs: [] });
    liveDone(boardHolding(theme), itemOf(theme), { themePulls: { kind: "ok", pulls } });
    await waitFor(() => expect(one(".lb-pull-facts").textContent).toContain("GitHub に聞けません"));
    expect(one(".lb-pull-facts").textContent).not.toContain("検査はありません");
  });

  it("打ち切りは、PR の節を出さず、理由と時刻を出す", async () => {
    liveDone(board, itemOf(abandoned));
    await listed();
    const facts = one(".lb-pull-facts").textContent;
    expect(facts).toContain("打ち切った時刻");
    expect(facts).toContain("打ち切りの理由");
    expect(screen.queryByText("GitHub に聞けません。")).toBeNull();
  });

  it("まだ進んでいる要求では、進捗へのリンクを出す", async () => {
    liveDone(boardHolding(waiting, other), itemOf(other));
    await waitFor(() => expect(screen.getByText("この要求は、まだ進んでいます。")).toBeDefined());
    expect(screen.getByRole("link", { name: "進捗で見る" }).getAttribute("href")).toBe(
      formatRoute({ scope: { kind: "all" }, item: itemOf(other) }),
    );
  });
});

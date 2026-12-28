import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { LoopBoard, Pulls, Theme } from "@/contract/loop-board.types";
import { VIEW_NAMES } from "@/interface/copy/ui-labels";
import { appPullWith, boardOf, boardWith, loopOf, loopWith, themeOf } from "../support/boards";
import { renderBoard } from "../support/render-board";

afterEach(cleanup);

const loop = loopOf("scene1");
const cardOf = (title: string): HTMLElement => {
  const card = screen.getByRole("link", { name: title }).closest<HTMLElement>(".lb-card");
  if (card === null) {
    throw new Error(`「${title}」のカードが無い`);
  }
  return card;
};
const replaced = (theme: Theme, over: Partial<Theme>): LoopBoard =>
  loopWith(loop, { themes: loop.themes.map((t) => (t.lane === theme.lane ? { ...t, ...over } : t)) });

describe("カンバンの列とカード", () => {
  it("5列をいつも出し、空の列はそう書く", () => {
    renderBoard(boardWith(loopWith(loop, { themes: [] })));
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
      "受け付け",
      "設計",
      "実装",
      "検査とレビュー",
      "マージ待ち",
    ]);
    expect(screen.getAllByText("ここには今ありません")).toHaveLength(5);
  });

  it("「ほか n件」を押すと、その列のカードが全部出る", async () => {
    const seed = themeOf(loop, "running");
    const added = Array.from(
      { length: 9 },
      (_, n): Theme => ({ ...seed, step: "implement", lane: `r1/x${String(n)}` }),
    );
    const { container } = renderBoard(boardWith(loopWith(loop, { themes: added })));
    const cards = (): number => container.querySelectorAll(".lb-card").length;
    expect(cards()).toBe(8);
    await userEvent.setup().click(screen.getByRole("button", { name: "ほか1件" }));
    expect(cards()).toBe(9);
  });

  it("マージ待ちのカードは、PR のリンクと様子と、先にマージする PR を出す", () => {
    const theme = themeOf(loop, "awaiting_merge");
    const changed = { number: 259, url: "https://example.test/259", after: [248, 249] };
    const prs = theme.prs.map((pr) => ({ ...pr, ...changed }));
    renderBoard(boardWith(replaced(theme, { prs })));
    const card = cardOf(theme.title.reveal());
    expect(within(card).getByRole("link", { name: /PR/ }).getAttribute("href")).toBe("https://example.test/259");
    expect(card.textContent).toContain("PR #259");
    expect(card.querySelector(".lb-chips")?.textContent).toContain("draft");
    expect(card.textContent).toContain("先に #248・#249");
  });

  it.each([
    ["passed", "GitHub に確認中"],
    ["failed", "検査に落ちた"],
    ["merging", "main を取り込み中"],
  ] as const)("記録の検査が %s のマージ待ちは「%s」を出す", (checks, label) => {
    const theme = themeOf(loop, "awaiting_merge");
    const prs = theme.prs.map((pr) => ({ ...pr, state: "open" as const, checks }));
    renderBoard(boardWith(replaced(theme, { prs })));
    expect(cardOf(theme.title.reveal()).querySelector(".lb-chips")?.textContent).toContain(label);
  });

  it("やり直しとスライスは下の行に出し、状態の字は今のステップのまま", () => {
    const theme = themeOf(loop, "running");
    const over = { step: "implement", lap: 3, slices: { done: 1, total: 3 }, human: true } as const;
    renderBoard(boardWith(replaced(theme, over)));
    const card = cardOf(theme.title.reveal());
    expect(card.querySelector(".lb-chips")?.textContent).toBe("実行中");
    expect(card.querySelector(".lb-place")?.textContent).toBe("人の要求");
    expect(card.querySelector(".lb-card-foot")?.textContent).toMatch(/^やり直し 3回目・スライス 3本中2本目・/);
  });

  it("受け付け中のループは、押せないカードを出し、件数に数えない", () => {
    const intake = loopWith(loop, { themes: [], round: { ...loop.round, phase: "intake" } });
    const { container } = renderBoard(boardWith(intake));
    const card = container.querySelector<HTMLElement>(".lb-card");
    expect(card?.textContent).toContain("要求を集めて、採るテーマを決めています");
    expect(card?.querySelector("a")).toBeNull();
    expect(container.querySelector(".lb-col-count")?.textContent).toBe("0");
  });

  it("周が終わったループを選ぶと、カンバンの代わりに数字を出す", () => {
    const ended = loopOf("scene6");
    const { container } = renderBoard(boardWith(ended), { scope: { kind: "loop", key: ended.key } });
    expect(container.querySelector(".lb-kanban")).toBeNull();
    expect(container.querySelector(".lb-final")).not.toBeNull();
  });
});

describe("マージ待ちの列と、GitHub の返事", () => {
  const theme = themeOf(loop, "awaiting_merge");
  const prs = theme.prs.map((pr) => ({ ...pr, state: "open" as const, checks: "passed" as const }));
  const board = boardWith(replaced(theme, { prs }));
  const listed: Pulls = {
    schema: 2,
    canMerge: false,
    merging: null,
    unknown: [],
    pulls: prs.map((pr) => appPullWith({ loop: loop.key, lane: theme.lane, number: pr.number ?? 0 })),
  };
  const checking: Pulls = {
    ...listed,
    pulls: listed.pulls.map((pull) => ({ ...pull, checks: "running", blocked: "checks" })),
  };
  const shownWith = (given: Parameters<typeof renderBoard>[1]) => {
    const { container } = renderBoard(board, given);
    const card = cardOf(theme.title.reveal());
    const line = container.querySelector(".lb-col-ready");
    return [card.querySelector(".lb-chips")?.textContent, line?.textContent];
  };

  it.each([
    ["返事が来る前", {}, "GitHub に確認中", ""],
    ["返事が来ない", { pullsLoad: "failed" }, "確認できません", ""],
    ["返事が来た後", { pulls: listed }, "マージできます", "マージできます 1"],
    ["返事が来て、マージできる物が無い", { pulls: checking }, "検査中", "マージできます 0"],
  ] as const)("%s", (_name, given, chip, line) => {
    expect(shownWith(given)).toEqual([chip, line]);
  });

  it("行き先の1行は押せず、画面の名から作った字で、アイコンは読み上げない", () => {
    renderBoard(board);
    const go = cardOf(theme.title.reveal()).querySelector(".lb-card-go");
    expect(go?.tagName).toBe("P");
    expect(go?.textContent).toBe(`${VIEW_NAMES.done}で開く`);
    expect(go?.querySelector("a, button")).toBeNull();
    expect(go?.querySelector("svg")?.closest('[aria-hidden="true"]')).not.toBeNull();
  });

  it("空のマージ待ちの列には、数の行を出さない", () => {
    const { container } = renderBoard(boardWith(loopWith(loop, { themes: [] })));
    expect(container.querySelector(".lb-col-ready")).toBeNull();
  });

  it("場所の行は項目ごとに包み、リポジトリの名の途中で折れない形にする", () => {
    const { container } = renderBoard(boardOf("scene2"));
    const line = container.querySelector(".lb-card .lb-place");
    const parts = [...(line?.querySelectorAll(".lb-part") ?? [])].map((part) => part.textContent);
    expect(parts).toHaveLength(3);
    expect(parts.map((part) => part?.endsWith("・"))).toEqual([true, true, false]);
    expect(parts.join("")).toBe(line?.textContent);
  });

  it("人か AI かは、点とバッジでなく場所の行の字で出す", () => {
    const { container } = renderBoard(board);
    expect(container.querySelector(".lb-col-head [aria-hidden]")).toBeNull();
    expect(cardOf(theme.title.reveal()).querySelectorAll(".lb-chips > *")).toHaveLength(1);
    expect(cardOf(theme.title.reveal()).querySelector(".lb-place")?.textContent).toBe(
      theme.human ? "人の要求" : "AI の要求",
    );
  });
});

describe("終わった周", () => {
  const ended = loopOf("scene6");
  const scope = { kind: "loop", key: ended.key } as const;
  const headings = (): readonly (string | null)[] =>
    screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);

  it("マージ済みと対応待ちの数と、3つの組の見出しを出す", () => {
    const { container } = renderBoard(boardWith(ended), { scope });
    const top = container.querySelector(".lb-final-top");
    expect([...(top?.querySelectorAll("div") ?? [])].map((d) => d.textContent)).toEqual([
      "マージ済み8件",
      "あなたの対応待ち0件",
    ]);
    expect(headings()).toEqual(["結果", "手間", "内訳"]);
    expect(container.querySelector(".lb-head-line")?.textContent).toBe("第1周。次は、見送った要求を見返せます");
  });

  it("見送りが無ければ、頭の1文は周の終わりだけ", () => {
    const { container } = renderBoard(boardWith(loopWith(ended, { deferred: [] })), { scope });
    expect(container.querySelector(".lb-head-line")?.textContent).toBe("第1周・終わり");
  });

  it("PR が3件に足りなければ、数だけを大きく出し、組は出さない", () => {
    const few = loopWith(ended, { figures: { ...ended.figures, prs: 2 } });
    const { container } = renderBoard(boardWith(few), { scope });
    expect(container.querySelector(".lb-final-top")?.textContent).toContain("マージ済み8件");
    expect(container.querySelector(".lb-groups")).toBeNull();
    expect(screen.getByText("周の数字は、PR 3件から")).toBeDefined();
  });
});

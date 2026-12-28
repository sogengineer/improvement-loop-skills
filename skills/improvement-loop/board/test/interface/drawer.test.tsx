import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import { loopOf, themeOf } from "../support/boards";
import { button, drawerIn, figureIn, liveLoop, openUrl, stopNamesIn } from "../support/live-board";
import { lightsIn } from "../support/render-board";

afterEach(cleanup);

const board = loopOf("scene2");
const asking = themeOf(board, "asking");
const confirmIn = (root: ParentNode): HTMLElement => {
  const found = root.querySelector<HTMLElement>(".lb-drawer dialog[role='alertdialog']");
  if (found === null) {
    throw new Error("確認の窓が無い");
  }
  return found;
};
const opened = (root: ParentNode): Promise<void> => waitFor(() => expect(drawerIn(root)).not.toBeNull());

const quitting = (quit: "merge" | "none"): LoopBoard => ({
  ...board,
  themes: board.themes.map((t) => ({
    ...t,
    turns: t.turns.map((turn) => (turn.kind === "question" ? { ...turn, question: { ...turn.question, quit } } : turn)),
  })),
});

describe("テーマの引き出し", () => {
  it("URL から直に開くとそのテーマの引き出しが出て、無いテーマならカンバンだけ", async () => {
    const run = liveLoop([board], asking.lane);
    await opened(run.container);
    expect(drawerIn(run.container)?.querySelector("h2")?.textContent).toContain("リファクタリング");
    cleanup();
    const none = liveLoop([board], "r9/none");
    await waitFor(() => expect(none.container.querySelector(".lb-card")).not.toBeNull());
    expect(drawerIn(none.container)).toBeNull();
  });

  it("「閉じる」と Esc で閉じ、URL から外し、焦点は元のカードへ戻る", async () => {
    const run = liveLoop([board], asking.lane);
    await opened(run.container);
    await run.user.click(button("閉じる"));
    await waitFor(() =>
      expect(document.activeElement?.getAttribute("href")).toContain(encodeURIComponent(asking.lane)),
    );
    expect(run.urlHash.pushed.at(-1)).toBe(`#loop=${board.key}`);
    run.urlHash.change(openUrl(board, asking.lane));
    await opened(run.container);
    run.urlHash.escape();
    await waitFor(() => expect(drawerIn(run.container)).toBeNull());
  });

  it("「このテーマをやめる」は確認の窓を通り、「やめずに戻る」では送らない", async () => {
    const run = liveLoop([board], asking.lane);
    await opened(run.container);
    await run.user.click(button("このテーマをやめる"));
    const dialog = confirmIn(run.container);
    await waitFor(() => expect(dialog.hasAttribute("open")).toBe(true));
    expect(run.answers.sent).toEqual([]);
    await run.user.click(within(dialog).getByRole("button", { name: "やめずに戻る" }));
    expect(run.answers.sent).toEqual([]);
    await run.user.click(button("このテーマをやめる"));
    await run.user.click(within(confirmIn(run.container)).getByRole("button", { name: "このテーマをやめる" }));
    expect(run.answers.sent[0]?.request).toStrictEqual({
      kind: "instruct",
      instruction: "abandon",
      lane: asking.turns[0]?.lane,
      at: asking.turns[0]?.at,
    });
  });

  it("main の取り込みは、その言葉でやめる。やめられない番には「やめる」を出さない", async () => {
    const merge = liveLoop([quitting("merge")], asking.lane);
    await opened(merge.container);
    expect(screen.getAllByText("main の取り込みをやめますか")).toHaveLength(1);
    expect(button("main の取り込みをやめる")).toBeDefined();
    cleanup();
    const none = liveLoop([quitting("none")], asking.lane);
    await opened(none.container);
    expect(screen.queryByRole("button", { name: /やめる/ })).toBeNull();
  });

  it("戻った道は下の行に「2回目」「3回目」と出る", async () => {
    const redo = board.themes.find((t) => t.lap > 1);
    const run = liveLoop([board], redo?.lane ?? "");
    await waitFor(() => expect(figureIn(run.container)).not.toBeNull());
    expect(drawerIn(run.container)?.querySelector(".lb-route-flat .react-flow__edges")).not.toBeNull();
    const names = stopNamesIn(run.container).join("、");
    expect(names).toContain("2回目");
    expect(names).toContain("3回目");
  });

  it("開いても回る光は1つだけ", async () => {
    const run = liveLoop([board], asking.lane);
    await opened(run.container);
    expect(lightsIn(document)).toBe(1);
  });

  it("開いているテーマがマージ済み・打ち切りになっても落ちない", async () => {
    for (const state of ["merged", "abandoned"] as const) {
      const moved: LoopBoard = {
        ...board,
        themes: board.themes.map((t) => (t.lane === asking.lane ? { ...t, state, turns: [] } : t)),
      };
      const run = liveLoop([moved], asking.lane);
      await waitFor(() => expect(figureIn(run.container)).not.toBeNull());
      cleanup();
    }
  });

  it("題の上に、プロジェクトとループを出す。周は、前の周から残る要求にも今の番号が付くので出さない", async () => {
    const run = liveLoop([board], asking.lane);
    await opened(run.container);
    expect(drawerIn(run.container)?.querySelector("header p")?.textContent).toBe(
      "おうちアプリ・字の読み取りを良くする",
    );
  });
});

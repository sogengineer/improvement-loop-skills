import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import { formatRoute, type Scope } from "@/domain/route";
import { boardWith, loopOf, loopWith, NAMES } from "../support/boards";
import { fakePrefs } from "../support/fakes";
import { liveBoard, liveLoop } from "../support/live-board";
import { renderBoard } from "../support/render-board";

const renderLoop = (loop: LoopBoard) => renderBoard(boardWith(loop), { scope: { kind: "loop", key: loop.key } });

afterEach(cleanup);

const board = loopOf("scene6");
const titles = board.deferred.map((item) => item.title.reveal());
const rowOf = (title: string): HTMLElement => screen.getByRole("button", { name: title });
const regionOf = (row: HTMLElement): HTMLElement => {
  const region = document.getElementById(row.getAttribute("aria-controls") ?? "");
  if (region === null) {
    throw new Error("開く中身が無い");
  }
  return region;
};
/** happy-dom は Astryx の CSS を当てないため、隠れているかは開閉の部品が中身に付ける data-open で読む */
const shown = (row: HTMLElement): boolean => regionOf(row).dataset["open"] === "open";

describe("見送った要求の一覧", () => {
  it.each([
    ["周の終わりは開いている", "scene6", "true"],
    ["周の途中は閉じている", "scene1", "false"],
  ])("一覧の見出しは、%s", (_name, scene, expanded) => {
    renderLoop(loopOf(scene));
    expect(screen.getByRole("button", { name: /^見送った要求/ }).getAttribute("aria-expanded")).toBe(expanded);
  });

  it("周の終わりは、全部の題が見えて、条件は見えない", () => {
    renderLoop(board);
    expect(titles.length).toBeGreaterThan(1);
    for (const title of titles) {
      const row = rowOf(title);
      expect(row.getAttribute("aria-expanded")).toBe("false");
      expect(shown(row)).toBe(false);
      expect(regionOf(row).textContent).toContain("もう一度考えるとき");
    }
  });

  it("どの見本も、見送った要求の題が全部出る", () => {
    for (const name of NAMES) {
      const sample = loopOf(name);
      const { container } = renderLoop(sample);
      const shownTitles = [...container.querySelectorAll(".lb-deferred-title")].map((e) => e.textContent);
      const expected = sample.round.phase === "intake" ? [] : sample.deferred.map((item) => item.title.reveal());
      expect(shownTitles, name).toEqual(expected);
      expect(container.querySelectorAll("ul.lb-deferred > li"), name).toHaveLength(expected.length);
      cleanup();
    }
  });

  it("題を押すとその1件だけ条件が出て、もう一度押すと消える", async () => {
    renderLoop(board);
    const user = userEvent.setup();
    const [first = "", second = ""] = titles;
    await user.click(rowOf(first));
    expect(rowOf(first).getAttribute("aria-expanded")).toBe("true");
    expect(shown(rowOf(first))).toBe(true);
    expect(shown(rowOf(second))).toBe(false);
    await user.click(rowOf(second));
    expect(shown(rowOf(first))).toBe(true);
    expect(shown(rowOf(second))).toBe(true);
    await user.click(rowOf(first));
    expect(shown(rowOf(first))).toBe(false);
    expect(shown(rowOf(second))).toBe(true);
  });

  it("キーボードだけで開閉できる（AC2）", async () => {
    renderLoop(board);
    const user = userEvent.setup();
    const row = rowOf(titles[0] ?? "");
    for (let i = 0; i < 100 && document.activeElement !== row; i += 1) {
      await user.tab();
    }
    expect(document.activeElement).toBe(row);
    await user.keyboard("{Enter}");
    expect(shown(row)).toBe(true);
    await user.keyboard(" ");
    expect(shown(row)).toBe(false);
  });

  it("次の周に替わったら、前に開いた位置の題は閉じている", async () => {
    const live = liveLoop([board]);
    const first = titles[0] ?? "";
    await waitFor(() => expect(rowOf(first)).toBeDefined());
    await live.user.click(rowOf(first));
    expect(shown(rowOf(first))).toBe(true);
    live.poll({ ...board, round: { ...board.round, number: board.round.number + 1 } });
    await waitFor(() => expect(shown(rowOf(first))).toBe(false));
  });

  it("ほかのループを選んだら、前に開いた位置の題は閉じている", async () => {
    const other = loopWith(board, { key: "other" });
    const chosen = (loop: LoopBoard): Scope => ({ kind: "loop", key: loop.key });
    const live = liveBoard([boardWith(board, other)], null, "recorded", true, fakePrefs(), chosen(board));
    const first = titles[0] ?? "";
    await waitFor(() => expect(rowOf(first)).toBeDefined());
    await live.user.click(rowOf(first));
    expect(shown(rowOf(first))).toBe(true);
    live.urlHash.change(formatRoute({ scope: chosen(other), item: null }));
    await waitFor(() => expect(shown(rowOf(first))).toBe(false));
  });
});

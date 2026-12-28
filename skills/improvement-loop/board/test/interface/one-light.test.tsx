import { cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { doneItems } from "@/domain/views/done.view";
import { boardOf, NAMES, pullsOf } from "../support/boards";
import { lightsIn, renderBoard } from "../support/render-board";

afterEach(cleanup);

describe("光は画面に1つまで（TS3）", () => {
  for (const name of NAMES) {
    const board = boardOf(name);
    const lights = board.loops.some((loop) => loop.kind === "read" && loop.runner.state === "working") ? 1 : 0;
    it(`${name}: ランナーが動いていれば光は1つ、ほかは0`, () => {
      const { container } = renderBoard(board);
      expect(lightsIn(container)).toBe(lights);
    });
    it(`${name}: 完了の画面でも、光は増えない`, () => {
      const [item = null] = doneItems(board, { kind: "all" });
      const { container } = renderBoard(board, { view: "done", item, pulls: pullsOf() });
      expect(container.querySelector(".lb-main")?.getAttribute("data-view")).toBe("done");
      expect(lightsIn(container)).toBe(lights);
    });
    it(`${name}: まとめてマージが動いている知らせを出しても、光は増えない`, () => {
      const merging = { id: 1, phase: "merging" as const, endedAt: null, items: [] };
      const { container } = renderBoard(board, { view: "done", pulls: { ...pullsOf(), merging } });
      expect(container.querySelector(".lb-merge-note p")).not.toBeNull();
      expect(lightsIn(container)).toBe(lights);
    });
  }
});

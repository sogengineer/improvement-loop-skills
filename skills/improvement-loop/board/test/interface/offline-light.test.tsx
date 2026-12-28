import { cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { OFFLINE_AFTER_MS } from "@/domain/poll-delay";
import { boardOf, NAMES, NOW } from "../support/boards";
import { lightsIn, renderBoard } from "../support/render-board";

afterEach(cleanup);

/** Astryx の読み上げの欄も role=status を持つので、知らせは頭の行の中で探す */
const notice = (): Element | null => document.querySelector(".lb-head [role=status]");

const STALE = { now: NOW + OFFLINE_AFTER_MS + 1, lastOkAt: NOW };

describe("更新が止まったら知らせを出し、光は0（TS3）", () => {
  for (const name of NAMES) {
    it(`${name}: 最後に取れた時刻を添えて知らせる`, () => {
      const { container } = renderBoard(boardOf(name), STALE);
      expect(notice()?.textContent).toBe("更新が止まっています・09:12 の時点");
      expect(lightsIn(container)).toBe(0);
      cleanup();
      expect(lightsIn(renderBoard(boardOf(name), { ...STALE, view: "done" }).container)).toBe(0);
    });
  }

  it("境目: ちょうど OFFLINE_AFTER_MS のときはまだ出さず、1ms 過ぎると出す", () => {
    const board = boardOf("scene1");
    renderBoard(board, { now: NOW + OFFLINE_AFTER_MS });
    expect(notice()?.textContent).toBe("");
    cleanup();
    renderBoard(board, STALE);
    expect(notice()?.textContent).not.toBe("");
  });
});

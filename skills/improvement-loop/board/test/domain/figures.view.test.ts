import { describe, expect, it } from "vitest";
import { figuresView, isEnded } from "@/domain/views/figures.view";
import { loopOf, loopWith } from "../support/boards";

describe("周の数字", () => {
  it("PR が3件に足りない間は数字を出さない", () => {
    expect(figuresView(loopOf("scene1"))).toEqual({ kind: "few" });
  });

  it("3件からは3つ、周の終わりは大きい形", () => {
    expect(figuresView(loopOf("scene5"))).toMatchObject({
      kind: "some",
      figures: { percent: 50, untouched: 4, adopted: 8 },
    });
    expect(figuresView(loopOf("scene6"))).toMatchObject({
      kind: "final",
      merged: 8,
      figures: {
        median: { unit: "minutes", count: 46 },
        answer: { unit: "hours", count: 43 },
        asks: 5,
        restarts: 26,
        reschedules: 0,
      },
    });
  });

  it("中央の値が無い回と、採ったテーマが0の回", () => {
    const loop = loopOf("scene5");
    const view = figuresView(
      loopWith(loop, { figures: { ...loop.figures, medianMinutes: null, adopted: 0, tokens: [] } }),
    );
    expect(view).toMatchObject({ figures: { median: null, tokens: [] } });
  });

  it("PR が3件に足りずに終わった周も、大きい形でマージ済みの数を持つ", () => {
    const loop = loopOf("scene6");
    const few = loopWith(loop, { figures: { ...loop.figures, prs: 2 } });
    expect(figuresView(few)).toEqual({ kind: "final", merged: 8, figures: null });
  });

  it("閉じた周でも、開いたテーマか番があれば終わりにしない", () => {
    expect(isEnded(loopOf("scene6"))).toBe(true);
    expect(isEnded(loopWith(loopOf("scene6"), { turns: 1 }))).toBe(false);
    const loop = loopOf("scene5");
    expect(isEnded(loopWith(loop, { round: { ...loop.round, phase: "closed" } }))).toBe(false);
  });
});

import { describe, expect, it } from "vitest";
import { cardMark, type Mark, type Marked, stateMark } from "@/domain/marks";

const of = (given: Partial<Marked> & Pick<Marked, "state">): Mark => stateMark({ lap: 1, draft: false, ...given });

describe("状態の印", () => {
  it("あなたの対応待ちは黄か赤、実行中は青、済みは緑、ほかは灰", () => {
    expect(of({ state: "asking" })).toEqual({ kind: "asking", tone: "ask" });
    expect(of({ state: "escalated" })).toEqual({ kind: "escalated", tone: "stopped" });
    expect(of({ state: "running" })).toEqual({ kind: "running", tone: "now" });
    expect(of({ state: "running", lap: 2 })).toEqual({ kind: "redoing", tone: "now" });
    expect(of({ state: "merged" })).toEqual({ kind: "merged", tone: "done" });
    for (const state of ["received", "abandoned", "rescheduled", "paused", "waiting"] as const) {
      expect(of({ state })).toEqual({ kind: state, tone: "mute" });
    }
  });

  it("マージ待ちは draft かどうかで形を分ける", () => {
    expect(of({ state: "awaiting_merge" }).kind).toBe("ready");
    expect(of({ state: "awaiting_merge", draft: true }).kind).toBe("draft");
  });
});

describe("カードの状態の字の種類", () => {
  const card = { lap: 1, draft: false, started: true } as const;

  it("始めていない空き待ちと、動いている検査より後のステップを分ける", () => {
    expect(cardMark({ ...card, state: "waiting", step: "design", started: false })).toEqual({
      kind: "notStarted",
      tone: "mute",
    });
    expect(cardMark({ ...card, state: "waiting", step: "design" })).toEqual({ kind: "waiting", tone: "mute" });
    for (const [step, kind] of [
      ["check", "checking"],
      ["review", "reviewing"],
      ["accept", "accepting"],
      ["publish", "publishing"],
    ] as const) {
      expect(cardMark({ ...card, state: "running", step })).toEqual({ kind, tone: "now" });
      expect(cardMark({ ...card, state: "paused", step })).toEqual({ kind: "paused", tone: "mute" });
    }
    expect(cardMark({ ...card, state: "running", step: "retro" })).toEqual({ kind: "running", tone: "now" });
  });
});

import { describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import type { Scope } from "@/domain/route";
import { attentionView, turnQueue } from "@/domain/views/attention.view";
import { JST_OFFSET, loopOf, loopWith, runnerWith, themeOf } from "../support/boards";

const all: Scope = { kind: "all" };
const asked = loopOf("scene2");
const quiet = loopOf("scene1");
const stopped = (key: string): LoopBoard => loopWith(runnerWith(quiet, { canResume: true }), { key, turns: 1 });
const view = (...loops: readonly LoopBoard[]) => attentionView(loops, all, JST_OFFSET);

describe("番の順", () => {
  it("周の番が先、次にエスカレーション、問い。同じ種類はループをまたいで古い順", () => {
    const later = loopWith(asked, {
      key: "b",
      themes: asked.themes.map((t) => ({ ...t, turns: t.turns.map((turn) => ({ ...turn, at: turn.at - 1 })) })),
    });
    const [turn] = themeOf(asked, "asking").turns;
    const round = loopWith(quiet, { key: "r", roundTurns: turn === undefined ? [] : [turn] });
    const queue = turnQueue([asked, later, round]);
    expect(queue.map((o) => [o.item.loop, o.turn.kind])).toEqual([
      ["r", "question"],
      ["b", "escalation"],
      [asked.key, "escalation"],
      ["b", "question"],
      [asked.key, "question"],
      ["b", "question"],
      [asked.key, "question"],
    ]);
    expect(queue[0]).toMatchObject({ title: null, item: { lane: "round" } });
    expect(queue[1]?.item.lane).toBe(themeOf(later, "escalated").lane);
  });
});

describe("あなたの対応待ちの行", () => {
  it("0件なら出さない", () => {
    expect(view(quiet)).toBeNull();
    expect(view()).toBeNull();
  });

  it("問いだけなら、件数と先頭の題と開く先", () => {
    const [first] = turnQueue([asked]);
    expect(view(asked)).toEqual({
      count: 3,
      first: { href: `#item=${encodeURIComponent(first?.item.lane ?? "")}&in=${asked.key}`, title: first?.title },
      resume: null,
    });
  });

  it("再開待ちだけなら、開く番は無い", () => {
    expect(view(stopped("s"))).toMatchObject({
      count: 1,
      first: null,
      resume: { loop: "s", request: { kind: "restart" } },
    });
  });

  it("両方あれば合計し、再開待ちが2つなら並びの先頭から出す", () => {
    expect(view(asked, stopped("n"), stopped("o"))).toMatchObject({ count: 5, resume: { loop: "n" } });
    expect(view(asked, stopped("n"))?.first).not.toBeNull();
  });
});

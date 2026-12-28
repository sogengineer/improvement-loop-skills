import { describe, expect, it } from "vitest";
import type { AnyLoop, LoopBoard } from "@/contract/loop-board.types";
import type { PollOutcome } from "@/domain/poll-plan";
import {
  ALERTED_KEEP,
  type ArrivalTracker,
  alertedAfter,
  alertTag,
  type Fresh,
  NO_TRACKER,
  turnArrivals,
  turnKeys,
} from "@/domain/turn-arrivals";
import { boardWith, JST_OFFSET, loopOf, loopWith, runnerWith, unreadableOf } from "../support/boards";

const none = (): readonly string[] => [];
const ok = (...loops: readonly AnyLoop[]): PollOutcome => ({
  fetched: { kind: "ok", board: boardWith(...loops) },
  detail: null,
});
const quiet = loopOf("scene1");
const asked = loopOf("scene2");
const stopped = loopOf("scene4");
const arrive = (tracker: ArrivalTracker, outcome: PollOutcome, alerted = none) =>
  turnArrivals(tracker, outcome, alerted, JST_OFFSET);
const keysOf = (fresh: readonly Fresh[]) => fresh.map((f) => [f.loop, f.keys]);
const other = (loop: LoopBoard): LoopBoard => loopWith(loop, { key: "other", name: "別のループ" });

describe("新しい番", () => {
  it("番は問いとエスカレーションの宛先と時刻で見分け、停止と周の番も数える", () => {
    expect(turnKeys(asked)).toHaveLength(3);
    expect(turnKeys(quiet)).toEqual([]);
    expect(turnKeys(stopped)).toEqual(["stopped"]);
    const turn = asked.themes.flatMap((t) => t.turns)[0];
    expect(turnKeys(loopWith(quiet, { roundTurns: turn === undefined ? [] : [turn] }))).toHaveLength(1);
  });

  it("初めて見たループは知らせず、次に増えた番を知らせる", () => {
    const first = arrive(NO_TRACKER, ok(quiet));
    expect(first.fresh).toEqual([]);
    const second = arrive(first.tracker, ok(asked, other(asked)));
    expect(keysOf(second.fresh)).toEqual([[quiet.key, turnKeys(asked)]]);
    expect(second.fresh[0]?.title).toEqual({ kind: "named", name: asked.name });
    expect(arrive(second.tracker, ok(asked, other(asked))).fresh).toEqual([]);
  });

  it("2つのループで同時に増えた番は、ループごとに知らせる", () => {
    const first = arrive(NO_TRACKER, ok(quiet, other(quiet)));
    const second = arrive(first.tracker, ok(asked, other(asked)));
    expect(keysOf(second.fresh)).toEqual([
      [quiet.key, turnKeys(asked)],
      ["other", turnKeys(asked)],
    ]);
  });

  it("読めなくなったループと消えたループは、前の覚えを残す", () => {
    const first = arrive(NO_TRACKER, ok(asked, other(asked)));
    const gone = arrive(first.tracker, ok(unreadableOf(asked.key)));
    expect(gone).toEqual({ tracker: first.tracker, fresh: [] });
    expect(arrive(gone.tracker, ok(asked, other(asked))).fresh).toEqual([]);
  });

  it("取れない回は覚えを変えず、知らせた控えにある番は知らせない", () => {
    const first = arrive(NO_TRACKER, ok(quiet));
    expect(arrive(first.tracker, { fetched: { kind: "failed" }, detail: null })).toEqual({
      tracker: first.tracker,
      fresh: [],
    });
    expect(arrive(first.tracker, ok(asked), () => turnKeys(asked)).fresh).toEqual([]);
  });

  it("控えは重ねず、上限を超えた古い分を落とす", () => {
    const before = Array.from({ length: ALERTED_KEEP }, (_, i) => String(i));
    const after = alertedAfter(before, { loop: "1", title: { kind: "untitled" }, keys: ["0", "new"] });
    expect(after).toHaveLength(ALERTED_KEEP);
    expect(after.at(-1)).toBe("new");
    expect(after[0]).toBe("1");
    expect(alertTag("1", ["a", "b"])).toBe("loop-board:1:a,b");
  });

  it("停止が続く間は、合図の時刻だけが進んでも知らせ直さない", () => {
    let step = arrive(arrive(NO_TRACKER, ok(quiet)).tracker, ok(runnerWith(stopped, { signalAt: 1 })));
    expect(keysOf(step.fresh)).toEqual([[quiet.key, ["stopped"]]]);
    for (const signalAt of [2, 3, 4]) {
      step = arrive(step.tracker, ok(runnerWith(stopped, { signalAt })));
      expect(step.fresh).toEqual([]);
    }
  });

  it("動き出した後の次の停止は、控えがあってもまた知らせる", () => {
    let alerted: readonly string[] = [];
    const read = (): readonly string[] => alerted;
    let tracker = arrive(NO_TRACKER, ok(quiet), read).tracker;
    for (const round of [1, 2]) {
      const down = arrive(tracker, ok(stopped), read);
      expect(keysOf(down.fresh), `${String(round)}回目`).toEqual([[quiet.key, ["stopped"]]]);
      alerted = down.fresh.reduce(alertedAfter, alerted);
      tracker = arrive(down.tracker, ok(quiet), read).tracker;
    }
    expect(alerted).not.toContain("stopped");
  });

  it("停止したまま対応待ちが減っただけでは知らせない", () => {
    const both = loopWith(asked, { runner: stopped.runner });
    const first = arrive(NO_TRACKER, ok(both));
    expect(arrive(first.tracker, ok(loopWith(both, { themes: [] }))).fresh).toEqual([]);
  });
});

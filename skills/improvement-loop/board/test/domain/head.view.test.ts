import { describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import type { Scope } from "@/domain/route";
import { loopsIn } from "@/domain/scope";
import { headView, offersAlerts, pillView } from "@/domain/views/head.view";
import { kanbanView } from "@/domain/views/kanban.view";
import {
  boardOf,
  boardWith,
  JST_OFFSET,
  loopOf,
  loopWith,
  NAMES,
  NOW,
  runnerWith,
  themeOf,
  UNASKED,
  unreadableOf,
} from "../support/boards";

const one = (loop: LoopBoard) => headView(boardWith(loop), { kind: "loop", key: loop.key }, JST_OFFSET);
const line = (loop: LoopBoard) => one(loop).line;
const scene1 = loopOf("scene1");
const runner = (name: string, over: Partial<LoopBoard["runner"]>): LoopBoard => runnerWith(loopOf(name), over);

describe("頭の行の1文", () => {
  it("見本ごとの1文と合図の種類", () => {
    const kinds = NAMES.map((name) => [line(loopOf(name))?.kind ?? null, pillView([loopOf(name)], NOW)?.kind]);
    expect(kinds).toEqual([
      ["nextPr", "running"],
      [null, "running"],
      ["limited", "limited"],
      ["down", "down"],
      ["noQuestions", "running"],
      ["ended", "quiet"],
      ["intake", "intake"],
    ]);
  });

  it("止めた・止めている・予期せぬ停止と、時刻や合図の無い値", () => {
    expect(line(runner("scene1", { state: "halted" }))).toEqual({ kind: "halted" });
    expect(line(runner("scene1", { state: "stopping" }))).toEqual({ kind: "stopping" });
    expect(line(runner("scene1", { state: "stalled", why: "理由の文" }))).toEqual({ kind: "stalled", why: "理由の文" });
    expect(line(runner("scene3", { resumeAt: null }))).toEqual({ kind: "limited", clock: null });
    expect(line(runner("scene4", { signalAt: null }))).toEqual({ kind: "down", span: null });
    expect(line(runner("scene4", { signalAt: NOW - 59_999 }))).toEqual({ kind: "down", span: null });
    expect(line(runner("scene4", { signalAt: NOW - 60_000 }))).toEqual({
      kind: "down",
      span: { unit: "minutes", count: 1 },
    });
  });

  it("周の終わりは見送りの数を持ち、次の PR は見込みの時刻がある実行中が無ければ出さない", () => {
    expect(line(loopOf("scene6"))).toEqual({ kind: "ended", deferred: 2 });
    expect(line(loopWith(scene1, { themes: scene1.themes.map((t) => ({ ...t, forecast: null })) }))).toBeNull();
    expect(line(loopWith(scene1, { themes: [] }))).toBeNull();
  });
});

describe("画面の切り替え", () => {
  it("同じ範囲の2つのリンクを持ち、見ている方を選んだ形にする", () => {
    const scene = boardOf("scene1");
    const key = loopOf("scene1").key;
    expect(headView(scene, { kind: "loop", key }, JST_OFFSET).views).toMatchObject([
      { id: "progress", href: `#loop=${key}`, selected: true },
      { id: "done", href: `#loop=${key}&view=done`, selected: false },
    ]);
    const project = { kind: "project", id: "おうちアプリ" } as const;
    const done = headView(boardOf("scene2"), project, JST_OFFSET, "done");
    expect(done.views.map((v) => v.selected)).toEqual([false, true]);
  });
});

describe("切り替えに添える数", () => {
  const base = themeOf(scene1, "awaiting_merge");
  const waiting = loopWith(scene1, {
    themes: [base, { ...base, lane: "w2" }, { ...base, lane: "m", state: "merged" }],
    past: [{ ...base, lane: "old", state: "abandoned" }],
  });
  const gone = loopWith(scene1, {
    key: "gone",
    startedAt: 1,
    themes: [{ ...base, lane: "g", state: "merged" }],
    runner: { ...scene1.runner, state: "finished" },
  });
  const kept = loopWith(scene1, {
    key: "kept",
    startedAt: 2,
    themes: [{ ...base, lane: "k" }],
    runner: { ...scene1.runner, state: "finished" },
  });
  const board = boardWith(waiting, gone, kept);

  it("マージ待ちだけを数え、進捗のマージ待ちの列の数と同じ", () => {
    const loops = [waiting.key, "gone", "kept"].map((key) => ({ kind: "loop", key }) as const);
    for (const scope of [{ kind: "all" } as const, ...loops]) {
      const columns = kanbanView(loopsIn(board, scope), scope, JST_OFFSET, [], UNASKED);
      const count = columns.find((c) => c.id === "merge")?.count;
      expect(headView(board, scope, JST_OFFSET).views[1]?.count).toBe(count);
    }
    expect(headView(board, { kind: "all" }, JST_OFFSET).views[1]?.count).toBe(3);
  });
});

describe("頭の行の名", () => {
  const scene = boardOf("scene2");
  const head = (scope: Scope) => headView(scene, scope, JST_OFFSET);
  const project = { kind: "project", id: "おうちアプリ" } as const;

  it("すべて・プロジェクト・ループで、小見出しと題が替わる", () => {
    expect(head({ kind: "all" })).toMatchObject({
      crumb: { kind: "loops" },
      title: { kind: "all" },
      round: null,
      line: null,
    });
    expect(head(project)).toMatchObject({ crumb: { kind: "project" }, title: { kind: "name", name: "おうちアプリ" } });
    expect(head({ kind: "loop", key: "3f9a0c1be27d" })).toMatchObject({
      crumb: { kind: "name", name: "おうちアプリ" },
      title: { kind: "loop", title: { kind: "named" } },
      round: 1,
    });
  });

  it("指す物が無ければすべての形、読めないループは1文と合図を持たない", () => {
    expect(head({ kind: "loop", key: "nope" })).toMatchObject({ title: { kind: "all" }, pill: null });
    expect(head({ kind: "loop", key: "d9e8f7a6b5c4" })).toMatchObject({
      title: { kind: "loop" },
      round: null,
      line: null,
      pill: null,
    });
  });
});

describe("合図", () => {
  const still = (state: LoopBoard["runner"]["state"]): LoopBoard => runnerWith(scene1, { state, running: 0 });
  const intake = loopWith(scene1, { round: { ...scene1.round, phase: "intake" } });

  it("ループが無ければ出さない", () => {
    expect(pillView([], NOW)).toBeNull();
    expect(headView(boardWith(unreadableOf("u")), { kind: "all" }, JST_OFFSET).pill).toBeNull();
  });

  it("1つは、そのループの合図の長さと回る光", () => {
    expect(pillView([scene1], NOW)).toEqual({
      kind: "running",
      running: 4,
      ago: { kind: "ago", span: { unit: "minutes", count: 1 } },
      lit: true,
    });
    expect(pillView([runnerWith(scene1, { signalAt: NOW })], NOW)?.ago).toEqual({ kind: "now" });
    expect(pillView([runnerWith(scene1, { signalAt: null })], NOW)?.ago).toBeNull();
    expect(pillView([still("idle")], NOW)).toMatchObject({ kind: "quiet", lit: false });
    expect(pillView([still("stopping")], NOW)?.kind).toBe("stopping");
  });

  it("2つ以上で動いていれば合計を出し、受け付けだけなら受け付け中", () => {
    expect(pillView([scene1, scene1], NOW)).toEqual({ kind: "running", running: 8, ago: null, lit: true });
    expect(pillView([intake, still("down")], NOW)).toEqual({ kind: "intake", running: 4, ago: null, lit: true });
    expect(pillView([intake, scene1], NOW)?.kind).toBe("running");
  });

  it("どれも動いていなければ、いちばん重い様子を光なしで出す", () => {
    const order = ["stalled", "down", "limited", "stopping", "halted"] as const;
    for (const [i, kind] of order.entries()) {
      const loops = [still("idle"), ...order.slice(i).toReversed().map(still)];
      expect(pillView(loops, NOW)).toEqual({ kind, running: 0, ago: null, lit: false });
    }
    expect(pillView([still("idle"), still("finished")], NOW)?.kind).toBe("quiet");
  });
});

describe("通知のボタン", () => {
  it("番がまだ無く、この先に起きうる場面だけ", () => {
    const offered = NAMES.filter((name) => offersAlerts([loopOf(name)], "default"));
    expect(offered).toEqual(["scene1", "scene7"]);
    expect(offersAlerts([loopOf("scene2")], "granted")).toBe(true);
    expect(offersAlerts([runnerWith(scene1, { state: "idle" })], "default")).toBe(true);
    expect(offersAlerts([scene1, loopOf("scene2")], "default")).toBe(false);
    expect(offersAlerts([loopOf("scene6"), scene1], "default")).toBe(true);
    expect(offersAlerts([], "default")).toBe(false);
  });
});

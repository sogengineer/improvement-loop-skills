import { describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import { isPast, loopsIn, scopeState } from "@/domain/scope";
import { boardOf, boardWith, loopOf, loopWith, NOW, runnerWith, themeOf, unreadableOf } from "../support/boards";

const DAY = 86_400_000;
const base = loopWith(loopOf("scene6"), { key: "old", startedAt: NOW - 10 * DAY });
const newer = loopWith(loopOf("scene1"), { key: "new", startedAt: NOW - DAY });
const quiet = (signalAt: number | null): LoopBoard => runnerWith(base, { state: "idle", signalAt });

const keys = (loops: readonly LoopBoard[]): readonly string[] => loops.map((l) => l.key);

describe("前のループ", () => {
  it("同じリポジトリに新しいループがあり、終わっていれば前のループ", () => {
    expect(isPast(base, [base, newer], NOW)).toBe(true);
    expect(isPast(newer, [base, newer], NOW)).toBe(false);
  });

  it("新しいループが無ければ前のループにならない", () => {
    expect(isPast(base, [base], NOW)).toBe(false);
    const empty = loopWith(newer, { startedAt: null });
    expect(isPast(base, [base, empty], NOW)).toBe(false);
    expect(isPast(empty, [empty, newer], NOW)).toBe(false);
  });

  it("別のリポジトリと読めないループは数えない", () => {
    const other = loopWith(newer, { repo: { id: "x/y", name: "y" } });
    expect(isPast(base, [base, other, unreadableOf("u")], NOW)).toBe(false);
    expect(isPast(unreadableOf("u"), [newer], NOW)).toBe(false);
  });

  it("マージ待ちがあれば前のループにならない", () => {
    const waiting = loopWith(base, { themes: [themeOf(loopOf("scene1"), "awaiting_merge")] });
    expect(isPast(waiting, [waiting, newer], NOW)).toBe(false);
  });

  it("終わっていなくても、合図がちょうど3日無ければ前のループ", () => {
    expect(isPast(quiet(NOW - 3 * DAY), [newer], NOW)).toBe(true);
    expect(isPast(quiet(NOW - 3 * DAY + 1), [newer], NOW)).toBe(false);
  });

  it("合図が1度も無ければ、始めた時刻から数える", () => {
    expect(isPast(quiet(null), [newer], NOW)).toBe(true);
    const fresh = loopWith(quiet(null), { startedAt: NOW - 2 * DAY });
    expect(isPast(fresh, [newer], NOW)).toBe(false);
  });
});

describe("範囲に入るループ", () => {
  const web = loopWith(newer, { key: "web", repo: { id: "x/web", name: "web" }, startedAt: NOW - 2 * DAY });
  const empty = loopWith(newer, { key: "empty", repo: { id: "x/e", name: "e" }, startedAt: null });
  const elsewhere = unreadableOf("u", { project: { id: "tools", name: "tools" } });
  const board = boardWith(base, web, newer, empty, elsewhere);
  const project = { kind: "project", id: newer.project.id } as const;

  it("新しい順で、始まりの無いループは先頭。前のループと読めないループは入れない", () => {
    expect(keys(loopsIn(board, { kind: "all" }))).toEqual(["empty", "new", "web"]);
    expect(keys(loopsIn(board, project))).toEqual(["empty", "new", "web"]);
  });

  it("前のループは直に選んだときだけ入る", () => {
    expect(keys(loopsIn(board, { kind: "loop", key: "old" }))).toEqual(["old"]);
    expect(keys(loopsIn(board, { kind: "loop", key: "u" }))).toEqual([]);
  });

  it("範囲の様子は、1つも無い・指す物が無い・読めないを分ける", () => {
    expect(scopeState(boardWith(), { kind: "all" })).toBe("empty");
    expect(scopeState(board, { kind: "all" })).toBe("ok");
    expect(scopeState(board, { kind: "loop", key: "old" })).toBe("ok");
    expect(scopeState(board, { kind: "loop", key: "u" })).toBe("unreadable");
    expect(scopeState(board, { kind: "loop", key: "nope" })).toBe("missing");
    expect(scopeState(board, project)).toBe("ok");
    expect(scopeState(board, { ...project, id: "nope" })).toBe("missing");
  });

  it("見本の scene2 は、別のリポジトリのループを入れ、同じリポジトリの前のループは入れない", () => {
    const scene = boardOf("scene2");
    expect(keys(loopsIn(scene, { kind: "all" }))).toEqual(["b2c4d6e8f0a1", "3f9a0c1be27d"]);
    expect(scopeState(scene, { kind: "loop", key: "d9e8f7a6b5c4" })).toBe("unreadable");
  });
});

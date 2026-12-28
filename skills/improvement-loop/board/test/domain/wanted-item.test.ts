import { describe, expect, it } from "vitest";
import type { LoopBoard, Theme } from "@/contract/loop-board.types";
import type { Route } from "@/domain/route";
import { wantedItem } from "@/domain/wanted-item";
import { boardWith, loopOf, loopWith, themeOf } from "../support/boards";

const base = loopOf("scene1");
const seed = themeOf(base, "awaiting_merge");
const merged = (lane: string, endedAt: number): Theme => ({ ...seed, lane, state: "merged", endedAt });
const holding = (...themes: readonly Theme[]): LoopBoard => loopWith(base, { themes: [...themes], past: [] });
const at = (lane: string, loop = base.key) => ({ loop, lane });
const done: Route = { scope: { kind: "all" }, item: null, view: "done" };
const board = boardWith(holding(merged("a", 2), merged("b", 1)));

describe("中身を出す要求", () => {
  it("URL に item があればそれ。一覧に無くても同じ", () => {
    expect(wantedItem(board, { ...done, item: at("zz") }, at("a"))).toEqual(at("zz"));
    expect(wantedItem(null, { ...done, item: at("a") }, null)).toEqual(at("a"));
  });

  it("進捗で item が無い・板がまだ無いときは、無い", () => {
    expect(wantedItem(board, { scope: { kind: "all" }, item: null }, at("a"))).toBeNull();
    expect(wantedItem(null, done, at("a"))).toBeNull();
  });

  it("完了では一覧のいちばん上。並びが変わっても、まだ一覧にあれば前の物を保つ", () => {
    expect(wantedItem(board, done, null)).toEqual(at("a"));
    const moved = boardWith(holding(merged("a", 2), merged("b", 3)));
    expect(wantedItem(moved, done, at("a"))).toEqual(at("a"));
    expect(wantedItem(moved, done, null)).toEqual(at("b"));
  });

  it("開いている物が消えたら上へ移り、一覧が空なら無い", () => {
    expect(wantedItem(boardWith(holding(merged("b", 1))), done, at("a"))).toEqual(at("b"));
    expect(wantedItem(boardWith(holding()), done, at("a"))).toBeNull();
  });

  it("範囲が替わって前の物が外れたら、その範囲の上", () => {
    const other = loopWith(holding(merged("c", 1)), { key: "other" });
    const two = boardWith(holding(merged("a", 2)), other);
    const scoped: Route = { ...done, scope: { kind: "loop", key: "other" } };
    expect(wantedItem(two, scoped, at("a"))).toEqual(at("c", "other"));
  });
});

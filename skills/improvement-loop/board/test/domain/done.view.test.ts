import { describe, expect, it } from "vitest";
import type { LoopBoard, Theme } from "@/contract/loop-board.types";
import { openDetail } from "@/domain/open-detail";
import type { Scope } from "@/domain/route";
import { itemKey } from "@/domain/sending";
import { type DoneLook, doneItems, doneView } from "@/domain/views/done.view";
import { boardWith, JST_OFFSET, loopOf, loopWith, NOW, prWith, pullWith, themeOf } from "../support/boards";

const all: Scope = { kind: "all" };
const base = loopOf("scene1");
const seed = themeOf(base, "awaiting_merge");
const theme = (lane: string, over: Partial<Theme>): Theme => ({ ...seed, lane, ...over });
const awaiting = (lane: string, order: number | null = null): Theme => theme(lane, { prs: [prWith({ order })] });
const ended = (lane: string, state: "merged" | "abandoned", endedAt: number | null): Theme =>
  theme(lane, { state, endedAt });
const holding = (themes: readonly Theme[], over: Partial<LoopBoard> = {}): LoopBoard =>
  loopWith(base, { themes: [...themes], past: [], ...over });
const look: DoneLook = {
  pulls: null,
  pullsLoad: "ok",
  query: "",
  filter: "all",
  unfolded: [],
  open: null,
  now: NOW,
  offset: JST_OFFSET,
  picked: [],
  closedNote: null,
};
const view = (loops: readonly LoopBoard[], over: Partial<DoneLook> = {}, scope: Scope = all) =>
  doneView(boardWith(...loops), scope, { ...look, ...over });
const lanes = (loops: readonly LoopBoard[], over: Partial<DoneLook> = {}) =>
  view(loops, over).sections.map((s) => [s.id, s.rows.map((r) => new URLSearchParams(r.href.slice(1)).get("item"))]);

describe("完了の一覧の並び", () => {
  it("待ち・マージ済み・打ち切りの順で、待ちは順の番号、終わりは新しい順。空のまとまりは出さない", () => {
    const loop = holding(
      [
        ended("m-old", "merged", 1),
        ended("x-none", "abandoned", null),
        ended("x", "abandoned", 5),
        awaiting("w2", 2),
        awaiting("w1", 1),
        theme("running", { state: "running" }),
      ],
      { past: [ended("m-new", "merged", 9)] },
    );
    expect(lanes([loop])).toEqual([
      ["awaiting", ["w1", "w2"]],
      ["merged", ["m-new", "m-old"]],
      ["abandoned", ["x", "x-none"]],
    ]);
    expect(doneItems(boardWith(loop), all).map((i) => i.lane)).toEqual(["w1", "w2", "m-new", "m-old", "x", "x-none"]);
  });

  it("ループをまたぐと、待ちは新しいループから、同じ時刻の終わりも新しいループが先。前のループも入る", () => {
    const old = holding([awaiting("o-w"), ended("o-m", "merged", 3)], {
      key: "old",
      startedAt: 1,
      runner: { ...base.runner, state: "finished" },
    });
    const young = holding([awaiting("y-w"), ended("y-m", "merged", 3)], { key: "young", startedAt: 2 });
    expect(lanes([old, young])).toEqual([
      ["awaiting", ["y-w", "o-w"]],
      ["merged", ["y-m", "o-m"]],
    ]);
  });

  it("閉じたテーマを全部出し、行の先は完了の画面", () => {
    const merged = loopOf("scene6");
    expect(view([merged], {}, { kind: "loop", key: merged.key }).sections[0]?.rows).toHaveLength(8);
    const gone = holding([theme("a", { state: "abandoned", prs: [] })]);
    const own: Scope = { kind: "loop", key: gone.key };
    expect(view([gone], {}, own).sections).toMatchObject([
      { id: "abandoned", rows: [{ href: `#loop=${gone.key}&view=done&item=a`, prs: [], loop: null }] },
    ]);
  });
});

describe("行の中身", () => {
  const key = itemKey({ loop: base.key, lane: "a" });
  const rowOf = (loops: readonly LoopBoard[], over: Partial<DoneLook> = {}) => view(loops, over).sections[0]?.rows[0];

  it("待ちの時刻は GitHub で PR ができた時刻で、聞けていなければ無い", () => {
    const loop = holding([awaiting("a")]);
    expect(rowOf([loop])).toMatchObject({ at: null, state: "asking" });
    const pulls = {
      schema: 2,
      canMerge: false,
      merging: null,
      unknown: [],
      pulls: [pullWith({ loop: base.key, openedAt: NOW })],
    } as const;
    const row = rowOf([loop], { pulls: { ...pulls, unknown: [], pulls: [...pulls.pulls] } });
    expect(row).toMatchObject({ at: { kind: "today" }, state: "ready", selected: false, key });
    expect(rowOf([loop], { open: openDetail({ loop: base.key, lane: "a" }, true) })?.selected).toBe(true);
  });

  it("終わりの時刻は終わった時刻。範囲に2つ以上のループがあればループの名を持つ", () => {
    const loop = holding([ended("a", "merged", NOW)]);
    const row = rowOf([loop, holding([], { key: "b" })]);
    expect(row).toMatchObject({ at: { kind: "today" }, state: "merged", loop: { kind: "named" } });
    expect(rowOf([holding([ended("a", "merged", null)])])?.at).toBeNull();
  });

  it("番号の無い PR は出さず、リポジトリの名は PR がまたがるときだけ", () => {
    const url = (repo: string, n: number) => `https://github.com/example/${repo}/pull/${String(n)}`;
    const one = holding([
      theme("a", { prs: [prWith({ number: 3, url: url("ouchi-app", 3) }), prWith({ number: null })] }),
    ]);
    expect(rowOf([one])?.prs).toEqual([{ repo: null, number: 3 }]);
    const two = holding([
      theme("a", { prs: [prWith({ number: 41, url: url("server", 41) }), prWith({ number: 266, url: null })] }),
    ]);
    expect(rowOf([two])?.prs).toEqual([
      { repo: "server", number: 41 },
      { repo: "ouchi-app", number: 266 },
    ]);
  });
});

describe("探すと絞る", () => {
  const loop = holding([
    theme("a", { prs: [prWith({ number: 152 })], title: themeOf(base, "awaiting_merge").title }),
    theme("b", { state: "merged", prs: [prWith({ number: 7 }), prWith({ number: null })] }),
  ]);
  const found = (query: string) => view([loop], { query }).sections.map((s) => [s.id, s.count]);

  it("題の部分一致か、番号の頭で探す。全角と前後の空白は気にしない", () => {
    expect(found("  ")).toEqual([
      ["awaiting", 1],
      ["merged", 1],
    ]);
    expect(found(" #15 ")).toEqual([["awaiting", 1]]);
    expect(found("１５２")).toEqual([["awaiting", 1]]);
    expect(found("＃7")).toEqual([["merged", 1]]);
    expect(found("52")).toEqual([]);
    expect(found(seed.title.reveal().slice(0, 4))).toHaveLength(2);
  });

  it("絞るとそのまとまりだけ。合う物が無ければ noMatch、要求が無ければ none", () => {
    expect(view([loop], { filter: "merged" }).sections.map((s) => s.id)).toEqual(["merged"]);
    expect(view([loop], { filter: "abandoned" })).toMatchObject({ sections: [], empty: "noMatch" });
    expect(view([loop], { query: "どこにも無い字" }).empty).toBe("noMatch");
    expect(view([holding([])]).empty).toBe("none");
    expect(view([loop]).empty).toBeNull();
  });

  it("1つのまとまりは20件まで。開くと全部で、探しても同じ上限", () => {
    const many = holding(Array.from({ length: 23 }, (_, i) => ended(`m${String(i)}`, "merged", i)));
    const section = (over: Partial<DoneLook>) => view([many], over).sections[0];
    expect([section({})?.rows.length, section({})?.hidden, section({})?.count]).toEqual([20, 3, 23]);
    expect(section({ unfolded: ["merged"] })?.rows).toHaveLength(23);
    expect(section({ query: "#226" })?.rows).toHaveLength(20);
  });
});

describe("聞けないリポジトリ", () => {
  it("見ている範囲の物の名だけを1つずつ出す", () => {
    const pulls = {
      schema: 2,
      canMerge: false,
      merging: null,
      pulls: [],
      unknown: ["example/ouchi-app", "example/other"],
    } as const;
    const given = { ...pulls, pulls: [], unknown: [...pulls.unknown] };
    expect(view([holding([]), holding([], { key: "b" })], { pulls: given }).unknown).toEqual([base.repo.name]);
    expect(view([holding([])]).unknown).toEqual([]);
  });
});

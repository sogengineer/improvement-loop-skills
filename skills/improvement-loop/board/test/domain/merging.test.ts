import { describe, expect, it } from "vitest";
import type { LoopBoard, MergeBatch, Pulls, Theme } from "@/contract/loop-board.types";
import { isMerging, MERGE_LIMIT, mergeables, picksKept } from "@/domain/merging";
import { openDetail } from "@/domain/open-detail";
import { itemKey } from "@/domain/sending";
import { type DoneLook, doneView } from "@/domain/views/done.view";
import { mergeAskRow, mergeNote } from "@/domain/views/merge.view";
import {
  appPullWith,
  boardWith,
  JST_OFFSET,
  loopOf,
  loopWith,
  NOW,
  prWith,
  themeOf,
  unreadableOf,
} from "../support/boards";

const base = loopOf("scene1");
const seed = themeOf(base, "awaiting_merge");
const theme = (lane: string, number: number, over: Partial<Theme> = {}): Theme => ({
  ...seed,
  lane,
  prs: [prWith({ number })],
  ...over,
});
const pull = (lane: string, number: number, over: Partial<Pulls["pulls"][number]> = {}) =>
  appPullWith({ loop: base.key, lane, number, ...over });
const loop: LoopBoard = loopWith(base, {
  themes: [theme("a", 1), theme("b", 2), theme("c", 3, { state: "running" })],
  past: [theme("old", 4)],
});
const board = boardWith(loop, unreadableOf("u"));
const listed = (pulls: Pulls["pulls"], over: Partial<Pulls> = {}): Pulls => ({
  schema: 2,
  unknown: [],
  canMerge: true,
  merging: null,
  pulls,
  ...over,
});
const full = listed([pull("a", 1), pull("b", 2, { blocked: "conflict", conflict: "found" }), pull("old", 4)]);
const batch = (over: Partial<MergeBatch> = {}): MergeBatch => ({
  id: 7,
  phase: "merging",
  items: [],
  endedAt: null,
  ...over,
});
const keyOf = (lane: string): string => itemKey({ loop: base.key, lane });

describe("選べる要求", () => {
  it("マージ待ちで「マージできます」の要求だけを、前の周も含めて選べる。送る先頭は一覧と同じ表の物", () => {
    const able = mergeables(board, full, null);
    expect([...able.keys()]).toEqual([keyOf("a"), keyOf("old")]);
    expect(able.get(keyOf("a"))).toStrictEqual({
      item: { loop: base.key, lane: "a" },
      pulls: [{ repo: "example/ouchi-app", number: 1, base: "main", head: "0" }],
    });
  });

  it("ブラウザ版・PR の様子が無い間・マージが動いている間は空。終わった組は止めない", () => {
    expect(mergeables(board, null, null).size).toBe(0);
    expect(mergeables(board, { ...full, canMerge: false }, null).size).toBe(0);
    expect(mergeables(board, { ...full, merging: batch() }, null).size).toBe(0);
    expect(mergeables(board, { ...full, merging: batch({ endedAt: NOW }) }, null).size).toBe(2);
  });

  it("まとめてマージが動いているのは、終わった時刻が無い間", () => {
    expect([null, full, { ...full, merging: batch({ endedAt: NOW }) }].map(isMerging)).toEqual([false, false, false]);
    expect(isMerging({ ...full, merging: batch() })).toBe(true);
  });

  it("選べなくなった要求を外し、上限で切る。変わらなければ同じ物を返す", () => {
    const able = mergeables(board, full, null);
    const picked = [keyOf("a")];
    expect(picksKept(picked, able)).toBe(picked);
    expect(picksKept([keyOf("b"), keyOf("a")], able)).toEqual(picked);
    const many = Array.from({ length: MERGE_LIMIT + 1 }, (_, i) => String(i));
    const target = { item: { loop: "k", lane: "a" }, pulls: [] };
    expect(picksKept(many, new Map(many.map((key) => [key, target])))).toHaveLength(MERGE_LIMIT);
  });
});

const look: DoneLook = {
  pulls: full,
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
const view = (over: Partial<DoneLook> = {}) => doneView(board, { kind: "all" }, { ...look, ...over });
const picksIn = (over: Partial<DoneLook> = {}) => view(over).sections[0]?.rows.map((row) => row.pick);

describe("完了の一覧の選択", () => {
  it("マージ待ちの行だけがチェックを持ち、ブラウザ版はどの行も持たない", () => {
    expect(picksIn({ picked: [keyOf("a")] })).toEqual(["on", "locked", "off"]);
    for (const pulls of [null, { ...full, canMerge: false }]) {
      expect(picksIn({ pulls })).toEqual([null, null, null]);
      expect(view({ pulls }).sections[0]?.every).toBeNull();
    }
    const merged = boardWith(loopWith(base, { themes: [theme("m", 9, { state: "merged" })], past: [] }));
    expect(doneView(merged, { kind: "all" }, look).sections[0]).toMatchObject({
      every: null,
      rows: [{ pick: null }],
    });
  });

  it("見出しの右は、見えている選べる行をまとめて選び、全部選んであれば外す", () => {
    expect(view().sections[0]?.every).toEqual({ kind: "pick", keys: [keyOf("a"), keyOf("old")] });
    expect(view({ picked: [keyOf("a")] }).sections[0]?.every).toMatchObject({ kind: "pick" });
    expect(view({ picked: [keyOf("a"), keyOf("old")] }).sections[0]?.every).toEqual({ kind: "clear" });
    expect(view({ pulls: listed([]) }).sections[0]?.every).toBeNull();
  });

  it("見出しの右が選ぶのは上限まで。選び終えれば、残りがあっても外す", () => {
    const lanes = Array.from({ length: MERGE_LIMIT + 1 }, (_, i) => `t${String(i)}`);
    const many = boardWith(loopWith(base, { themes: lanes.map((lane, i) => theme(lane, i + 1)), past: [] }));
    const pulls = listed(lanes.map((lane, i) => pull(lane, i + 1)));
    const every = (picked: readonly string[]) =>
      doneView(many, { kind: "all" }, { ...look, pulls, picked, unfolded: ["awaiting"] }).sections[0]?.every;
    const first = lanes.slice(0, MERGE_LIMIT).map(keyOf);
    expect(every([])).toEqual({ kind: "pick", keys: first });
    expect(every(first)).toEqual({ kind: "clear" });
  });

  it("選んだ要求は一覧の順に並び、探して隠れていても入る。選べない物は入らない", () => {
    const found = view({ picked: [keyOf("old"), keyOf("b"), keyOf("a")], query: "どこにも無い字" });
    expect(found.sections).toEqual([]);
    expect(found.picks.map((row) => row.key)).toEqual([keyOf("a"), keyOf("old")]);
    expect(view().picks).toEqual([]);
  });

  it("開いた中身が新しければ、その先頭で選ぶ", () => {
    const open = openDetail({ loop: base.key, lane: "a" }, true);
    expect(view({ open, picked: [keyOf("a")] }).picks).toHaveLength(1);
  });
});

describe("確かめの窓の行", () => {
  const own = theme("a", 1);

  it("Approve が効いていない・検査が無い・取り込む先が main でないことを持つ", () => {
    const approved = { needed: true, state: "approved", at: NOW } as const;
    const row = (over: Partial<Pulls["pulls"][number]>) => mergeAskRow(loop, own, [pull("a", 1, over)]);
    expect(row({ approve: approved })).toMatchObject({
      key: keyOf("a"),
      title: seed.title,
      prs: [{ repo: null, number: 1 }],
      unapproved: false,
      unchecked: false,
      intoMain: true,
    });
    expect(row({ approve: { needed: false, state: "none", at: null }, checks: "none", base: "dev" })).toMatchObject({
      unapproved: true,
      unchecked: true,
      intoMain: false,
    });
    expect(row({ approve: null }).unapproved).toBe(true);
  });
});

describe("進み具合と結果の知らせ", () => {
  const items: MergeBatch["items"] = [
    { loop: base.key, lane: "a", result: "merged" },
    { loop: base.key, lane: "b", result: "conflict" },
    { loop: "gone", lane: "x", result: "" },
    { loop: base.key, lane: "old", result: "conflict" },
  ];
  const note = (over: Partial<MergeBatch>, closed: number | null = null) =>
    mergeNote(board, { kind: "all" }, { ...full, merging: batch({ items, ...over }) }, closed);

  it("組が無ければ出さない", () => {
    expect(mergeNote(board, { kind: "all" }, null, null)).toBeNull();
    expect(mergeNote(board, { kind: "all" }, full, null)).toBeNull();
    expect(view().note).toBeNull();
  });

  it("本人確認・何本目か・取りやめ", () => {
    expect(note({ phase: "confirming" })).toEqual({ kind: "confirming", id: 7, total: 4 });
    expect(note({})).toEqual({ kind: "merging", id: 7, at: 4, total: 4 });
    expect(note({ items: items.slice(2) })).toEqual({ kind: "merging", id: 7, at: 2, total: 2 });
    expect(note({ items: items.slice(0, 2) })).toEqual({ kind: "merging", id: 7, at: 2, total: 2 });
    expect(note({ phase: "canceled", endedAt: NOW })).toEqual({ kind: "canceled", id: 7 });
  });

  it("残った物は理由の語ごとに、出てきた順でまとめる。板に無い要求は PR を空にし、空の結果は送っていない扱い", () => {
    const href = (lane: string, of = base.key) => `#view=done&item=${lane}&in=${of}`;
    const found = note({ phase: "done", endedAt: NOW });
    expect(found).toMatchObject({ kind: "done", merged: 1 });
    const left = found?.kind === "done" ? found.left : [];
    expect(left.map((group) => [group.result, group.items.map((one) => [one.key, one.prs])])).toEqual([
      [
        "conflict",
        [
          [keyOf("b"), [{ repo: null, number: 2 }]],
          [keyOf("old"), [{ repo: null, number: 4 }]],
        ],
      ],
      ["unsent", [[itemKey({ loop: "gone", lane: "x" }), []]]],
    ]);
    expect(left[1]?.items[0]?.href).toContain("item=x");
    expect(left[1]?.items[0]?.href).not.toBe(href("x"));
  });

  it("違うブランチに入った要求は、マージした数に入れ、理由の並びにも出す", () => {
    const found = note({ phase: "done", endedAt: NOW, items: [{ loop: "gone", lane: "x", result: "elsewhere" }] });
    expect(found).toMatchObject({ kind: "done", merged: 1, left: [{ result: "elsewhere" }] });
  });

  it("閉じた知らせは出さない。動いている間は閉じた扱いにしない", () => {
    expect(note({ phase: "done", endedAt: NOW }, 7)).toBeNull();
    expect(note({ phase: "done", endedAt: NOW }, 6)).not.toBeNull();
    expect(note({}, 7)).not.toBeNull();
  });
});

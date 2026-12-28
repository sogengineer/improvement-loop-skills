import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import type { LoopBoard, MergeBatch, Pull, Pulls, Theme } from "@/contract/loop-board.types";
import { MERGE_LIMIT, mergeables } from "@/domain/merging";
import { pullState, pullTable, shownBoard } from "@/domain/pulls";
import { itemKey } from "@/domain/sending";
import { mergeAskRow, mergeNote } from "@/domain/views/merge.view";
import { pullView } from "@/domain/views/pull.view";
import {
  appPullWith,
  boardWith,
  JST_OFFSET,
  loopOf,
  loopWith,
  NOW,
  openAfter,
  prWith,
  themeOf,
  themePullsOf,
} from "../support/boards";

const base = loopOf("scene1");
const seed = themeOf(base, "awaiting_merge");

const SIZE = MERGE_LIMIT + 6;
const LANES = Array.from({ length: SIZE }, (_, i) => `t${String(i)}`);
const themes: readonly Theme[] = LANES.map((lane, i) => ({ ...seed, lane, prs: [prWith({ number: i + 1 })] }));
const loop: LoopBoard = loopWith(base, { themes: [...themes], past: [] });
const board = boardWith(loop);
const keys = LANES.map((lane) => itemKey({ loop: loop.key, lane }));

const approval = fc.option(
  fc.record({
    needed: fc.boolean(),
    state: fc.constantFrom("none", "approved", "changed"),
    at: fc.constant(NOW),
  }),
  { nil: null },
);
const blocked = fc.constantFrom<Pull["blocked"]>(
  "",
  "refused",
  "closed",
  "moved",
  "queue",
  "draft",
  "busy",
  "conflict",
  "unknown",
  "checks",
  "unapproved",
);
const looks = fc.record({
  state: fc.constantFrom<Pull["state"]>("open", "merged", "closed"),
  draft: fc.boolean(),
  conflict: fc.constantFrom<Pull["conflict"]>("none", "found", "unknown"),
  checks: fc.constantFrom<Pull["checks"]>("passed", "failed", "running", "none", "unknown"),
  approve: approval.filter((a) => a !== null),
  blocked,
});

const mostlyReady = fc.oneof(
  { weight: 30, arbitrary: fc.constant({ blocked: "" as const }) },
  { weight: 1, arbitrary: looks },
);
const listOf = (overs: readonly Partial<Pull>[], canMerge: boolean, merging: MergeBatch | null): Pulls => ({
  schema: 2,
  unknown: [],
  canMerge,
  merging,
  pulls: overs.map((over, i) => appPullWith({ ...over, loop: loop.key, lane: LANES[i] ?? "", number: i + 1 })),
});
const batch = fc.option(
  fc.record({
    id: fc.constant(1),
    phase: fc.constant("merging" as const),
    items: fc.constant<MergeBatch["items"]>([]),
    endedAt: fc.constantFrom(null, NOW),
  }),
  { nil: null, freq: 4 },
);
const lists = fc
  .tuple(
    fc.array(mostlyReady, { minLength: SIZE, maxLength: SIZE }),
    fc.oneof({ weight: 8, arbitrary: fc.constant(true) }, { weight: 1, arbitrary: fc.constant(false) }),
    batch,
  )
  .map(([overs, canMerge, merging]) => listOf(overs, canMerge, merging));

const someKeys = fc.oneof(fc.constant(keys), fc.subarray(keys));
const actions: fc.Arbitrary<ScreenAction> = fc.oneof(
  { weight: 4, arbitrary: fc.record({ type: fc.constant("picked" as const), keys: someKeys, on: fc.boolean() }) },
  {
    weight: 2,
    arbitrary: lists.map((pulls): ScreenAction => ({ type: "pulled", fetched: { kind: "ok", pulls } })),
  },
  fc.constantFrom<ScreenAction>(
    { type: "pulled", fetched: { kind: "badShape" } },
    { type: "routeChanged", route: { scope: { kind: "all" }, item: null, view: "done" } },
    { type: "routeChanged", route: { scope: { kind: "loop", key: loop.key }, item: null, view: "done" } },
    { type: "polled", outcome: { fetched: { kind: "badShape" }, detail: null }, at: NOW },
    { type: "polled", outcome: { fetched: { kind: "ok", board }, detail: null }, at: NOW },
    {
      type: "polled",
      outcome: {
        fetched: {
          kind: "ok",
          board: boardWith(
            loopWith(loop, { themes: themes.map((t, i) => (i % 2 === 0 ? t : { ...t, state: "running" })) }),
          ),
        },
        detail: null,
      },
      at: NOW,
    },
    { type: "changeReplied", change: { kind: "merge", targets: [] }, result: "started" },
    { type: "searched", query: "x" },
  ),
);

const ready = [
  { type: "routeChanged", route: { scope: { kind: "all" }, item: null, view: "done" } },
  { type: "polled", outcome: { fetched: { kind: "ok", board }, detail: null }, at: NOW },
  {
    type: "pulled",
    fetched: {
      kind: "ok",
      pulls: listOf(
        LANES.map(() => ({})),
        true,
        null,
      ),
    },
  },
] as const satisfies readonly ScreenAction[];

const ableIn = ({ board: held, sending, pulls, detail }: ScreenState): ReadonlyMap<string, unknown> =>
  held === null ? new Map() : mergeables(shownBoard(held, sending.accepted, pulls, detail), pulls, detail);

describe("まとめてマージの性質", () => {
  it("操作をどう並べても、選んだ要求は選べる物の中だけで、上限を超えない", () => {
    fc.assert(
      fc.property(fc.array(actions, { maxLength: 8 }), (list) => {
        let state = ready.reduce<ScreenState>(screenReducer, initialState());
        for (const action of list) {
          state = screenReducer(state, action);
          const able = ableIn(state);
          expect(state.picked.filter((key) => !able.has(key))).toEqual([]);
          expect(state.picked.length).toBeLessThanOrEqual(MERGE_LIMIT);
          expect(new Set(state.picked).size).toBe(state.picked.length);
        }
      }),
    );
  });

  const two = { ...seed, lane: "a", prs: [prWith({ number: 1 }), prWith({ number: 2, url: null })] };
  const overs = fc.array(fc.oneof(fc.constant({ blocked: "" as const }), looks), { minLength: 2, maxLength: 2 });
  const appPulls = (list: readonly Partial<Pull>[]) =>
    list.map((over, i) => appPullWith({ ...over, loop: loop.key, lane: "a", number: i + 1 }));

  it("アプリの値では、マージできますは、全部の blocked が空のときだけ", () => {
    fc.assert(
      fc.property(overs, fc.constantFrom("passed", "merging", "failed"), (list, checks) => {
        const prs = two.prs.map((pr) => ({ ...pr, checks }));
        const pulls = appPulls(list);
        expect(pullState({ ...two, prs }, pulls) === "ready").toBe(pulls.every((pull) => pull.blocked === ""));
      }),
    );
  });

  it("マージ待ちなら必ず3つのボタンが出て、マージを押せるなら主はマージで理由は無く、押せないなら理由がある", () => {
    const own = loopWith(base, { themes: [two], past: [] });
    const item = { loop: own.key, lane: "a" };
    const [sample] = themePullsOf().pulls;
    const reads = fc.constantFrom("heard", "failed", "unasked");
    fc.assert(
      fc.property(overs, reads, fc.nat(2), batch, (list, read, known, merging) => {
        const all = appPulls(list);
        const pulls: Pulls = { schema: 2, unknown: [], canMerge: true, merging, pulls: all.slice(0, known) };
        const data = {
          ...themePullsOf(),
          pulls: sample === undefined ? [] : all.map((pull) => ({ ...sample, ...pull })),
        };
        const open = openAfter(item, data, read);
        const table = pullTable(pulls, open);
        const shown = shownBoard(boardWith(own), {}, pulls, open);
        const found = pullView(shown, { kind: "all" }, open, {
          table,
          pulls,
          pullsLoad: "ok",
          changes: {},
          now: NOW,
          offset: JST_OFFSET,
        });
        const acts = found?.acts;
        if (acts === null || acts === "appOnly" || acts === undefined) {
          expect(["merged", "abandoned"]).toContain(found?.state);
          return;
        }
        expect(["approve", "merge", null]).toContain(acts.main);
        expect(acts.why === null).toBe(acts.merge.enabled);
        if (acts.merge.enabled) {
          expect(acts.main).toBe("merge");
        }
      }),
    );
  });

  const results = fc.constantFrom<MergeBatch["items"][number]["result"]>(
    "",
    "merged",
    "conflict",
    "moved",
    "failed",
    "unsure",
    "unsent",
    "partial",
  );

  it("終わった組は、マージした数と残った数の合計が要求の数で、同じ要求は1回だけ", () => {
    fc.assert(
      fc.property(fc.array(results, { maxLength: SIZE }), (list) => {
        const items = list.map((result, i) => ({ loop: loop.key, lane: LANES[i] ?? "", result }));
        const merging: MergeBatch = { id: 1, phase: "done", items, endedAt: NOW };
        const pulls: Pulls = { schema: 2, unknown: [], canMerge: true, merging, pulls: [] };
        const note = mergeNote(board, { kind: "all" }, pulls, null);
        if (note?.kind !== "done") {
          throw new Error("結果が無い");
        }
        const left = note.left.flatMap((group) => group.items.map((one) => one.key));
        expect(note.merged + left.length).toBe(items.length);
        expect(new Set(left).size).toBe(left.length);
        expect(new Set(note.left.map((group) => group.result)).size).toBe(note.left.length);
      }),
    );
  });

  it("確かめの窓を開いた後に別の先頭が届いても、窓の行の先頭は変わらない", () => {
    const own = themes[0] ?? seed;
    fc.assert(
      fc.property(fc.string(), fc.string(), (before, after) => {
        const listed = (head: string) => listOf([{ head }], true, null);
        let state = ready.reduce<ScreenState>(screenReducer, initialState());
        state = screenReducer(state, { type: "pulled", fetched: { kind: "ok", pulls: listed(before) } });
        const rows = [mergeAskRow(loop, own, state.pulls?.pulls ?? [])];
        state = screenReducer(state, { type: "mergeAsked", rows });
        state = screenReducer(state, { type: "pulled", fetched: { kind: "ok", pulls: listed(after) } });
        state = screenReducer(state, {
          type: "polled",
          outcome: { fetched: { kind: "ok", board }, detail: null },
          at: 1,
        });
        expect(state.ask?.flatMap((row) => row.target.pulls.map((pull) => pull.head))).toEqual([before]);
      }),
    );
  });
});

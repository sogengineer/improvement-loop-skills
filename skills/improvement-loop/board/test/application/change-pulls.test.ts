import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import { type ChangeDeps, changePulls } from "@/application/use-cases/change-pulls.use-case";
import { readOrder, readPulls } from "@/application/use-cases/poll-board.use-case";
import type { ChangeResult, Pulls } from "@/contract/loop-board.types";
import { type Change, changeKey } from "@/domain/changes";
import { openDetail } from "@/domain/open-detail";
import type { BoardFetch, PullsFetch } from "@/domain/poll-plan";
import type { Scope } from "@/domain/route";
import { itemKey } from "@/domain/sending";
import {
  appPullWith,
  boardOf,
  boardWith,
  detailOf,
  loopOf,
  loopWith,
  NOW,
  prWith,
  pullsOf,
  themeOf,
  themePullsOf,
} from "../support/boards";
import {
  fakeAnswerSink,
  fakeChangeSink,
  fakeClock,
  fakeLanguage,
  fakeLocation,
  fakeNotifier,
  fakePrefs,
  fakeSource,
  fakeSteerSink,
  fakeTalkSink,
} from "../support/fakes";

const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
const KEY = loopOf("scene1").key;
const item = { loop: KEY, lane: "a" };
const act: Change = { kind: "act", item, act: "approve", pulls: [] };

const source = () =>
  fakeSource(
    [{ kind: "ok", board: boardOf("scene1") }],
    () => ({ kind: "ok", detail: detailOf("returned") }),
    { kind: "ok", pulls: pullsOf() },
    { kind: "ok", pulls: themePullsOf() },
  );

function run(reply: ChangeResult | Promise<ChangeResult>, over: Partial<ChangeDeps> = {}) {
  const sink = fakeChangeSink(reply);
  const deps: ChangeDeps = {
    sink,
    source: source(),
    clock: fakeClock(NOW),
    reads: { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() },
    opened: () => openDetail(item, true),
    ...over,
  };
  const actions: ScreenAction[] = [];
  const inFlight = new Set<string>();
  const change = (next: Change): void => {
    changePulls(deps, inFlight, (action) => actions.push(action), next);
  };
  return { sink, actions, inFlight, change, types: () => actions.map((a) => a.type) };
}

const REREAD = ["detailed", "polled", "pulled"];
const sorted = (list: readonly string[]) => list.toSorted((a, b) => a.localeCompare(b));

describe("書く操作の手順", () => {
  it("送る様子を知らせ、全部を読み直して状態に入れた後で返りを知らせる", async () => {
    const given = run("moved");
    given.change(act);
    await settle();
    expect(given.types()[0]).toBe("changeSent");
    expect(sorted(given.types().slice(1, -1))).toEqual(REREAD);
    expect(given.actions.at(-1)).toEqual({ type: "changeReplied", change: act, result: "moved" });
    expect(given.actions.find((a) => a.type === "polled")).toMatchObject({
      outcome: { fetched: { kind: "ok" }, detail: { item, theme: { kind: "ok" } } },
      at: NOW,
    });
  });

  it("同じ鍵を送っている間は口を呼ばず、別の要求なら呼ぶ。返った後はまた送れる", async () => {
    const given = run("recorded");
    given.change(act);
    given.change({ ...act, act: "draft" });
    expect(given.sink.sent).toEqual([act]);
    given.change({ ...act, item: { loop: KEY, lane: "b" } });
    expect(given.sink.sent).toHaveLength(2);
    await settle();
    given.change(act);
    expect(given.sink.sent).toHaveLength(3);
  });

  it("応答が無ければ読み直さない。口が投げたら failed にして読み直す", async () => {
    const silent = run("unreachable");
    silent.change(act);
    await settle();
    expect(silent.types()).toEqual(["changeSent", "changeReplied"]);
    const thrown = run("recorded", { sink: { send: () => Promise.reject(new Error("x")) } });
    thrown.change(act);
    await settle();
    expect(thrown.actions.at(-1)).toMatchObject({ type: "changeReplied", result: "failed" });
    expect(thrown.types()).toHaveLength(5);
  });

  it("読み直しの1つが投げても、残りは状態に入れる", async () => {
    const fail = () => Promise.reject(new Error("x"));
    for (const [broken, left] of [
      ["fetchBoard", REREAD],
      ["fetchTheme", REREAD],
      ["fetchThemePulls", ["polled", "pulled"]],
      ["fetchPulls", ["detailed", "polled"]],
    ] as const) {
      const given = run("recorded", { source: { ...source(), [broken]: fail } });
      given.change(act);
      await settle();
      const reread = given.types().slice(1, -1);
      expect(sorted(reread), broken).toEqual(left);
      expect(given.types().at(-1)).toBe("changeReplied");
    }
  });

  it("開いている要求が無ければ、板と一覧だけを入れる", async () => {
    const given = run("recorded", { opened: () => null });
    given.change(act);
    await settle();
    expect(sorted(given.types().slice(1, -1))).toEqual(["polled", "pulled"]);
  });

  it("知らせる所が投げても、次に同じ操作を送れる", async () => {
    const sink = fakeChangeSink("unreachable");
    const inFlight = new Set<string>();
    const deps: ChangeDeps = {
      sink,
      source: source(),
      clock: fakeClock(NOW),
      reads: { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() },
      opened: () => null,
    };
    const dispatch = (action: ScreenAction): void => {
      if (action.type === "changeReplied") {
        throw new Error("x");
      }
    };
    changePulls(deps, inFlight, dispatch, act);
    await settle();
    expect(inFlight.has(changeKey(act))).toBe(false);
  });

  const lost = { kind: "failed" } as const;
  const cut = {
    ...source(),
    fetchBoard: () => Promise.resolve(lost),
    fetchTheme: () => Promise.resolve(lost),
    fetchPulls: () => Promise.resolve(lost),
    fetchThemePulls: () => Promise.resolve(lost),
  };
  it.each([
    ["書いた後の読み直しが届かなくても、書く前に始めた読みは入れない", "recorded", false],
    ["応答が無ければ書けたか分からないので、前に始めた読みを入れる", "unreachable", true],
  ] as const)("%s", async (_name, reply, admitted) => {
    const reads = { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() };
    const before = Object.entries(reads).map(([name, read]) => ({ name, read, order: read.begin() }));
    const given = run(reply, { reads, source: cut });
    given.change(act);
    await settle();
    expect(given.types().at(-1)).toBe("changeReplied");
    for (const { name, read, order } of before) {
      expect(read.admits(order, { kind: "ok" }), name).toBe(admitted);
    }
  });

  it("後で始めた読みより遅れて返った pulls.json は入れない", async () => {
    const reads = readOrder();
    const late: { resolve: (value: PullsFetch) => void } = { resolve: () => undefined };
    const older: Pulls = { ...pullsOf(), unknown: ["old"] };
    const slow = { ...source(), fetchPulls: () => new Promise<PullsFetch>((resolve) => (late.resolve = resolve)) };
    const first = readPulls(slow, reads);
    expect(await readPulls(source(), reads)).toEqual({ kind: "ok", pulls: pullsOf() });
    late.resolve({ kind: "ok", pulls: older });
    expect(await first).toBeNull();
    const given = run("recorded", {
      reads: { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: reads },
      source: slow,
    });
    given.change(act);
    await settle();
    await readPulls(source(), reads);
    late.resolve({ kind: "ok", pulls: older });
    await settle();
    expect(given.types()).not.toContain("pulled");
  });

  it("後で始めた板の読みより遅れて返った板は入れない", async () => {
    const reads = { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() };
    const late: { resolve: () => void } = { resolve: () => undefined };
    const slow = {
      ...source(),
      fetchBoard: () =>
        new Promise<BoardFetch>((resolve) => {
          late.resolve = () => resolve({ kind: "ok", board: boardOf("scene1") });
        }),
    };
    const given = run("recorded", { reads, source: slow });
    given.change(act);
    await settle();
    reads.board.admits(reads.board.begin(), { kind: "ok" });
    late.resolve();
    await settle();
    expect(given.types()).not.toContain("polled");
    expect(given.types().at(-1)).toBe("changeReplied");
  });

  it("画面の手順は、始めた状態の中身を使って読み直す", async () => {
    const sink = fakeChangeSink("recorded");
    const session = boardSession({
      source: source(),
      clock: fakeClock(NOW),
      prefs: fakePrefs(),
      notifier: fakeNotifier(),
      urlHash: fakeLocation(`#loop=${KEY}&view=done&item=a`),
      answers: fakeAnswerSink(),
      changes: sink,
      steers: fakeSteerSink(),
      talks: fakeTalkSink(),
      language: fakeLanguage(),
    });
    const actions: ScreenAction[] = [];
    session.change((a) => actions.push(a), act);
    await settle();
    expect(sink.sent).toEqual([act]);
    expect(actions.map((a) => a.type)).toContain("detailed");
  });
});

describe("書く操作の状態", () => {
  const apply = (state: ScreenState, ...actions: readonly ScreenAction[]): ScreenState =>
    actions.reduce(screenReducer, state);
  const merge: Change = { kind: "merge", targets: [] };
  const mode: Change = { kind: "mode", repo: "o/r", approve: "optional" };
  const failed = (change: Change): readonly ScreenAction[] => [
    { type: "changeSent", change },
    { type: "changeReplied", change, result: "busy" },
  ];

  it("確かめの窓は開くときも閉じるときも、前のマージの失敗を忘れる", () => {
    const state = apply(initialState(), ...failed(merge));
    expect(Object.keys(state.changes)).toHaveLength(1);
    for (const rows of [[], null]) {
      expect(apply(state, { type: "mergeAsked", rows })).toMatchObject({ ask: rows, changes: {} });
    }
  });

  it("マージが始まったら窓を閉じる。始められなければ開いたまま理由を持つ", () => {
    const asked = apply(initialState(), { type: "mergeAsked", rows: [] });
    expect(apply(asked, ...failed(merge)).ask).toEqual([]);
    const started = apply(
      asked,
      { type: "changeSent", change: merge },
      { type: "changeReplied", change: merge, result: "started" },
    );
    expect(started).toMatchObject({ ask: null, picked: [], changes: {} });
  });

  it("知らせを閉じた番号を持ち、設定の窓は閉じるときに失敗を忘れる", () => {
    expect(apply(initialState(), { type: "noteClosed", id: 3 }).closedNote).toBe(3);
    const open = apply(initialState(), { type: "modesOpened", open: true }, ...failed(mode));
    expect(open).toMatchObject({ modesOpen: true });
    expect(Object.keys(open.changes)).toHaveLength(1);
    expect(apply(open, { type: "modesOpened", open: false })).toMatchObject({ modesOpen: false, changes: {} });
  });

  it("別の要求へ移ると確かめの窓を閉じ、前の要求の失敗を忘れる。駅だけの移りでは残す", () => {
    const go = (lane: string | null, at?: number): ScreenAction => ({
      type: "routeChanged",
      route: {
        scope: { kind: "all" },
        item: lane === null ? null : { loop: KEY, lane },
        ...(at === undefined ? {} : { at }),
      },
    });
    const state = apply(initialState(), go("a"), ...failed(act), { type: "mergeAsked", rows: [] });
    expect(apply(state, go("a", 1))).toMatchObject({ ask: [], changes: state.changes });
    expect(apply(state, go("b"))).toMatchObject({ ask: null, changes: {} });
    const none = apply(initialState(), ...failed(act), { type: "mergeAsked", rows: [] });
    expect(apply(none, go("b"))).toMatchObject({ ask: null, changes: none.changes });
  });

  it("板が無くなれば選択を外す", () => {
    const state = apply(initialState(), { type: "picked", keys: ["x", "x"], on: true });
    expect(state.picked).toEqual([]);
    expect(apply(state, { type: "picked", keys: ["x"], on: false }).picked).toEqual([]);
  });
});

describe("選択の状態", () => {
  const apply = (state: ScreenState, ...actions: readonly ScreenAction[]): ScreenState =>
    actions.reduce(screenReducer, state);
  const base = loopOf("scene1");
  const theme = { ...themeOf(base, "awaiting_merge"), lane: "a", prs: [prWith()] };
  const board = boardWith(loopWith(base, { themes: [theme], past: [] }));
  const key = itemKey(item);
  const pulls = (over: Partial<Pulls["pulls"][number]> = {}, merging: Pulls["merging"] = null): ScreenAction => ({
    type: "pulled",
    fetched: {
      kind: "ok",
      pulls: { schema: 2, unknown: [], canMerge: true, merging, pulls: [appPullWith({ ...item, ...over })] },
    },
  });
  const go = (scope: Scope): ScreenAction => ({ type: "routeChanged", route: { scope, item: null, view: "done" } });
  const picked = apply(
    initialState(),
    go({ kind: "all" }),
    { type: "polled", outcome: { fetched: { kind: "ok", board }, detail: null }, at: NOW },
    pulls(),
    { type: "picked", keys: [key], on: true },
  );

  it("足して外せる。同じ範囲の読み直しでは残る", () => {
    expect(picked.picked).toEqual([key]);
    expect(apply(picked, pulls(), go({ kind: "all" })).picked).toBe(picked.picked);
    expect(apply(picked, { type: "picked", keys: [key], on: false }).picked).toEqual([]);
  });

  it("コンフリクトになる・まとめてマージが始まる・マージ待ちでなくなると外れ、範囲が替わると空になる", () => {
    expect(apply(picked, pulls({ conflict: "found", blocked: "conflict" })).picked).toEqual([]);
    expect(apply(picked, pulls({}, { id: 1, phase: "merging", items: [], endedAt: null })).picked).toEqual([]);
    expect(apply(picked, pulls({ state: "merged", blocked: "closed", endedAt: NOW })).picked).toEqual([]);
    expect(apply(picked, go({ kind: "loop", key: base.key })).picked).toEqual([]);
  });
});

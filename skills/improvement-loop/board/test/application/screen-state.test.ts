import { describe, expect, it } from "vitest";
import { initialState, type ScreenState, screenReducer } from "@/application/screen-state";
import type { AnyLoop } from "@/contract/loop-board.types";
import type { BoardFetch } from "@/domain/poll-plan";
import type { Route } from "@/domain/route";
import { draftKey, haltKey, itemKey, sendKey } from "@/domain/sending";
import { boardOf, boardWith, detailOf, loopOf, pullsOf, pullWith, runnerWith, unreadableOf } from "../support/boards";

const board = boardOf("scene1");
const loop = loopOf("scene1");
const polled = (state: ScreenState, fetched: BoardFetch, at = 100): ScreenState =>
  screenReducer(state, { type: "polled", outcome: { fetched, detail: null }, at });
const loaded = polled(initialState(), { kind: "ok", board });
const go = (state: ScreenState, route: Partial<Route>): ScreenState =>
  screenReducer(state, { type: "routeChanged", route: { scope: { kind: "all" }, item: null, ...route } });
const open = (state: ScreenState, lane: string | null): ScreenState =>
  go(state, { item: lane === null ? null : { loop: "1", lane } });

describe("画面の状態", () => {
  it("始まりは読み込み中で、読めたらデータと時刻を持つ", () => {
    expect(initialState()).toMatchObject({ load: "loading", closed: [] });
    expect(loaded).toMatchObject({ load: "ok", board, lastOkAt: 100 });
  });

  it("届かない回は前のデータを残し、まだ無ければ届かないと出す", () => {
    expect(polled(loaded, { kind: "failed" }, 200)).toBe(loaded);
    expect(polled(initialState(), { kind: "failed" }).load).toBe("failed");
  });

  it("版か形が違う回はデータを外して理由を出す", () => {
    for (const kind of ["newerSchema", "badShape"] as const) {
      expect(polled(loaded, { kind })).toMatchObject({ load: kind, board: null });
    }
  });

  it("範囲を替えてもデータは捨てず、開いた列と確かめの窓だけ忘れる", () => {
    let state = screenReducer(loaded, { type: "unfolded", column: "implement" });
    state = screenReducer(state, { type: "confirm", turn: haltKey(loop.key) });
    expect(open(state, "r1/a").unfolded).toEqual(["implement"]);
    const moved = go(state, { scope: { kind: "loop", key: "2" } });
    expect(moved).toMatchObject({ board, load: "ok", lastOkAt: 100, unfolded: [], confirming: null });
  });

  it("引き出しを移ると確認の窓を閉じ、直前の引き出しを覚える", () => {
    let state = screenReducer(open(loaded, "r1/a"), { type: "confirm", turn: "t" });
    expect(state.confirming).toBe("t");
    state = open(state, null);
    expect(state).toMatchObject({ confirming: null, lastItem: { loop: "1", lane: "r1/a" } });
  });

  it("プロジェクトの開閉を覚え、同じものを重ねない", () => {
    const fold = (state: ScreenState, closed: boolean): ScreenState =>
      screenReducer(state, { type: "folded", project: "p", closed });
    const closed = fold(fold(loaded, true), true);
    expect(closed.closed).toEqual(["p"]);
    expect(fold(closed, false).closed).toEqual([]);
  });

  it("狭い幅で開いた一覧は、範囲を替えると閉じ、引き出しを開いただけでは閉じない", () => {
    const opened = screenReducer(loaded, { type: "navOpened", open: true });
    expect(opened.navOpen).toBe(true);
    expect(open(opened, "r1/a").navOpen).toBe(true);
    expect(go(opened, { scope: { kind: "loop", key: "2" } }).navOpen).toBe(false);
    expect(screenReducer(opened, { type: "navOpened", open: false }).navOpen).toBe(false);
  });

  it("通知の許可・下書き・送る様子を持つ", () => {
    const request = { kind: "restart" } as const;
    const key = draftKey("1", "r1/a", "q1", 1);
    let state = screenReducer(loaded, { type: "alertsChanged", permission: "granted" });
    state = screenReducer(state, { type: "drafted", key, draft: { choice: "a", text: "" } });
    state = screenReducer(state, { type: "sent", loop: "1", request });
    expect(state.alerts).toBe("granted");
    expect(state.sending.drafts[key]).toEqual({ choice: "a", text: "" });
    expect(state.sending.sends[sendKey("1", request)]).toEqual({ kind: "sending" });
    state = screenReducer(state, { type: "replied", loop: "1", request, result: "busy" });
    expect(state.sending.sends[sendKey("1", request)]).toEqual({ kind: "failed", result: "busy" });
  });

  it("引き出しを移った後に届いた「記録していない」は、その引き出しを開くまで残し、離れると忘れる", () => {
    const request = { kind: "instruct", instruction: "retry", lane: "r1/a", at: 1 } as const;
    const item = itemKey({ loop: "1", lane: "r1/a" });
    let state = screenReducer(open(loaded, "r1/a"), { type: "sent", loop: "1", request });
    state = open(state, "r1/b");
    state = screenReducer(state, { type: "replied", loop: "1", request, result: "gone", item });
    state = open(state, "r1/a");
    expect(state.sending.sends[sendKey("1", request)]).toMatchObject({ result: "gone" });
    state = open(state, null);
    expect(state.sending.sends[sendKey("1", request)]).toBeUndefined();
  });
});

describe("開いている要求の中身", () => {
  const item = { loop: "1", lane: "r1/a" };
  const itemId = itemKey(item);
  const detail = detailOf("asking");
  const fetched = { kind: "ok", detail } as const;
  const detailed = (state: ScreenState, of = item): ScreenState =>
    screenReducer(state, { type: "detailed", detail: { item: of, theme: fetched, pulls: null } });
  const opened = open(loaded, "r1/a");

  it("始めの状態も URL から作り、要求が替わると捨てて作り直す", () => {
    const route: Route = { scope: { kind: "all" }, item };
    expect(initialState(route).detail).toEqual({ item, theme: { load: "loading", data: null }, pulls: null });
    expect(initialState().detail).toBeNull();
    expect(open(detailed(opened), "r1/b").detail).toMatchObject({ theme: { load: "loading", data: null } });
    expect(open(detailed(opened), null).detail).toBeNull();
  });

  it("駅だけの移りでは中身を残す", () => {
    const read = detailed(opened);
    const moved = go(read, { item: { loop: "1", lane: "r1/a" }, at: 2 });
    expect(moved.detail).toBe(read.detail);
  });

  it("駅だけの移りでは、受け付けた番の覚えも残す", () => {
    const request = { kind: "instruct", instruction: "retry", lane: "r1/a", at: 1 } as const;
    const sent = screenReducer(opened, { type: "replied", loop: "1", request, result: "recorded", item: itemId });
    const moved = go(sent, { item: { loop: "1", lane: "r1/a" }, at: 0 });
    expect(moved.sending).toBe(sent.sending);
  });

  it("1回の読みの板と中身は一緒に入り、板が届かなくても中身は入る", () => {
    const outcome = { fetched: { kind: "failed" }, detail: { item, theme: fetched, pulls: null } } as const;
    const state = screenReducer(opened, { type: "polled", outcome, at: 200 });
    expect(state).toMatchObject({ board, detail: { theme: { load: "ok", data: detail } } });
  });

  it("別の要求へ移った後に着いた物は捨てる", () => {
    const next = open(opened, "r1/b");
    expect(detailed(next)).toBe(next);
  });
});

describe("完了の画面の状態", () => {
  const done: Route = { scope: { kind: "all" }, item: null, view: "done" };
  const list = screenReducer(loaded, { type: "routeChanged", route: done });
  const waiting = loop.themes.find((t) => t.state === "awaiting_merge");
  const top = { loop: loop.key, lane: waiting?.lane ?? "" };

  it("item が無ければ一覧の一番上を開き、GitHub の中身も待つ。同じ物なら状態を保つ", () => {
    expect(list.detail).toMatchObject({ item: top, pulls: { load: "loading", data: null } });
    expect(screenReducer(list, { type: "searched", query: "字" })).toMatchObject({ query: "字", detail: list.detail });
    expect(screenReducer(list, { type: "searched", query: "字" }).detail).toBe(list.detail);
    expect(screenReducer(list, { type: "filtered", filter: "merged" }).filter).toBe("merged");
    expect(go(list, {}).detail).toBeNull();
  });

  it("板が着く前の item は、そのまま開く", () => {
    const route: Route = { ...done, item: top };
    expect(initialState(route).detail).toMatchObject({ item: top, pulls: { load: "loading" } });
    expect(initialState(done).detail).toBeNull();
    expect(polled(initialState(done), { kind: "ok", board }).detail).toMatchObject({ item: top });
  });

  it("PR の一覧は、届かない回は前の物を残してコンフリクトなしだけを分からないに替え、形や版が違えば外す", () => {
    const pulls = pullsOf();
    const lost = { type: "pulled", fetched: { kind: "failed" } } as const;
    const read = screenReducer(list, { type: "pulled", fetched: { kind: "ok", pulls } });
    expect(read.pulls).toBe(pulls);
    expect(screenReducer(list, lost).pulls).toBeNull();
    const kept = screenReducer(read, lost).pulls;
    expect(kept?.pulls.map((pull) => pull.number)).toEqual(pulls.pulls.map((pull) => pull.number));
    expect(pulls.pulls.map((pull) => pull.conflict)).toEqual(["none", "found", "unknown", "none"]);
    expect(kept?.pulls.map((pull) => pull.conflict)).toEqual(["unknown", "found", "unknown", "none"]);
    expect(screenReducer(screenReducer(read, lost), { type: "pulled", fetched: { kind: "ok", pulls } }).pulls).toBe(
      pulls,
    );
    for (const kind of ["badShape", "newerSchema"] as const) {
      expect(screenReducer(read, { type: "pulled", fetched: { kind } }).pulls).toBeNull();
    }
  });

  it("届かない回は、押せていた PR も押せなくし、前からの押せない理由は替えない", () => {
    const blockedAfterLost = (over: Parameters<typeof pullWith>[0]) => {
      const pulls = { ...pullsOf(), pulls: [pullWith(over)] };
      const read = screenReducer(list, { type: "pulled", fetched: { kind: "ok", pulls } });
      return screenReducer(read, { type: "pulled", fetched: { kind: "failed" } }).pulls?.pulls[0]?.blocked;
    };
    expect(blockedAfterLost({ blocked: "" })).toBe("unknown");
    expect(blockedAfterLost({ blocked: "unapproved" })).toBe("unapproved");
    expect(blockedAfterLost({ blocked: "closed", state: "merged" })).toBe("closed");
  });

  it("GitHub でマージ済みになって一覧の順が替わっても、開いている物は替わらない", () => {
    const merged = pullWith({ ...top, number: waiting?.prs[0]?.number ?? 0, state: "merged" });
    const pulls = { ...pullsOf(), pulls: [merged] };
    const read = screenReducer(list, { type: "pulled", fetched: { kind: "ok", pulls } });
    expect(read.detail).toBe(list.detail);
  });
});

describe("「ループを止める」の確認の窓", () => {
  const second = { ...loop, key: "2" };
  const halted = runnerWith(loop, { canHalt: false });
  const asked = screenReducer(loaded, { type: "confirm", turn: haltKey(loop.key) });
  const confirmAfter = (state: ScreenState, ...loops: AnyLoop[]) =>
    polled(state, { kind: "ok", board: boardWith(...loops) }).confirming;

  it("開いたときのループが止められる間だけ開いたまま", () => {
    expect(confirmAfter(asked, loop)).toBe(haltKey(loop.key));
    expect(confirmAfter(asked, halted, second)).toBeNull();
    expect(confirmAfter(asked, unreadableOf(loop.key), second)).toBeNull();
    expect(polled(asked, { kind: "badShape" }).confirming).toBeNull();
  });

  it("番の確かめの窓は、止められるかに依らない", () => {
    const turn = screenReducer(loaded, { type: "confirm", turn: "t" });
    expect(confirmAfter(turn, halted)).toBe("t");
  });
});

describe("PR の一覧の読みの様子", () => {
  const listed = pullsOf();
  const read = (state: ScreenState): ScreenState =>
    screenReducer(state, { type: "pulled", fetched: { kind: "ok", pulls: listed } });

  it("始めは読み込み中で、届く・失敗・届くで替わる。失敗しても PR は残す", () => {
    const first = initialState();
    expect(first.pullsLoad).toBe("loading");
    const arrived = read(first);
    expect(arrived.pullsLoad).toBe("ok");
    const lost = screenReducer(arrived, { type: "pulled", fetched: { kind: "failed" } });
    expect(lost.pullsLoad).toBe("failed");
    expect(lost.pulls?.pulls).toHaveLength(listed.pulls.length);
    expect(read(lost).pullsLoad).toBe("ok");
  });

  it("版か形が違う返事は、その理由を持つ", () => {
    for (const kind of ["newerSchema", "badShape"] as const) {
      expect(screenReducer(initialState(), { type: "pulled", fetched: { kind } }).pullsLoad).toBe(kind);
    }
  });
});

describe("解説動画の状態", () => {
  it("動画の操作は動画の状態だけを替え、変わらなければ同じ状態を返す", () => {
    const item = { loop: "1", lane: "r1/a" };
    const chosen = screenReducer(loaded, { type: "videoSelected", item, number: 2 });
    expect(chosen.video.selected).not.toEqual(loaded.video.selected);
    expect(screenReducer(chosen, { type: "videoPlayed", ranges: [], duration: 1 })).toBe(chosen);
    const asked = screenReducer(chosen, { type: "videoRemoveAsked", item, number: 2, seen: "s" });
    expect(asked.video.dialog).toEqual({ kind: "remove", item, number: 2, seen: "s" });
    for (const type of ["videoClosed", "videoUnplayable"] as const) {
      expect(screenReducer(asked, { type }).video.selected).toEqual(chosen.video.selected);
    }
    const ask = { act: "remove", item, number: 2, seen: "s" } as const;
    const sent = screenReducer(chosen, { type: "videoAsked", ask });
    expect(screenReducer(sent, { type: "videoReplied", ask, reply: { kind: "started" } })).toBe(sent);
    expect(screenReducer(sent, { type: "videoHeard", item, fetched: { kind: "failed" } })).toBe(sent);
  });
});

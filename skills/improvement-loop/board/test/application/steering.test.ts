import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import { FreeText } from "@/contract/free-text";
import type { SteerResult } from "@/contract/loop-board.types";
import { formatRoute, type Item, ROUND_LANE, type Route } from "@/domain/route";
import { type Addition, type QueuedRequest, type SteerDraft, targetKey } from "@/domain/steering";
import { boardWith, loopWith, NOW, runningRound } from "../support/boards";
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

const item = { loop: "k", lane: "r1/a" };
const other = { loop: "k", lane: "r1/b" };
const all = { kind: "all" } as const;
const progress: Route = { scope: all, item: null };
const drawer: Route = { scope: all, item };
const steer = (chosen: Route["item"]): Route => ({ scope: all, view: "steer", item: chosen });
const draft: SteerDraft = { title: "", change: "字", criteria: "" };
const blank: SteerDraft = { title: "", change: " ", criteria: "\n" };
const queued: QueuedRequest = { loop: "k", name: "n.md", title: new FreeText("題") };
const cancel: Addition = { kind: "cancel", loop: "k", name: "n.md" };
const add: Addition = { kind: "steer", item, text: "字" };
const request: Addition = { kind: "request", loop: "k", title: "題", body: "" };
const key = targetKey(item);

const run = (state: ScreenState, ...actions: readonly ScreenAction[]): ScreenState =>
  actions.reduce(screenReducer, state);
const to = (route: Route): ScreenAction => ({ type: "routeChanged", route });
const drafted = (at: string, value: SteerDraft = draft): ScreenAction => ({
  type: "steerDrafted",
  key: at,
  draft: value,
});
const replied = (addition: Addition, result: SteerResult): ScreenAction => ({ type: "addReplied", addition, result });
const sent = (addition: Addition): ScreenAction => ({ type: "addSent", addition });
const carried = (from: Route["item"], into: Item): ScreenAction => ({ type: "steerCarried", from, to: into });

describe("追加の指定の状態", () => {
  it("開く前にいた所は、外から入ると覚え、中で保ち、出ると忘れる", () => {
    const start = initialState(drawer);
    expect(run(start, to(progress)).steerFrom).toBeNull();
    const inside = run(start, to(steer(item)));
    expect(inside.steerFrom).toEqual(drawer);
    expect(run(inside, to(steer(other))).steerFrom).toEqual(drawer);
    expect(run(inside, to(progress)).steerFrom).toBeNull();
    expect(initialState(steer(item)).steerFrom).toBeNull();
  });

  it("移ると、送っている物と今の宛先の物のほかの様子を忘れる", () => {
    const state = run(initialState(steer(item)), sent(add), replied(request, "failed"), replied(cancel, "gone"));
    expect(Object.keys(run(state, to(steer(item))).steering.adds)).toEqual([key]);
    const round = targetKey({ loop: "k", lane: ROUND_LANE });
    const moved = run(state, to(steer({ loop: "k", lane: ROUND_LANE })));
    expect(Object.keys(moved.steering.adds)).toEqual([key, round]);
    expect(Object.keys(run(state, to(progress)).steering.adds)).toEqual([key]);
  });

  it("下書きは送っている間は受けず、書き始めると届いた様子が消える", () => {
    const sending = run(initialState(), drafted(key), sent(add));
    expect(run(sending, drafted(key, blank)).steering).toBe(sending.steering);
    const added = run(sending, replied(add, "recorded"));
    expect(added.steering).toEqual({ drafts: {}, adds: { [key]: { kind: "added" } } });
    expect(run(added, drafted(key)).steering.adds).toEqual({});
  });

  it("通らなければ下書きを残す", () => {
    const state = run(initialState(), drafted(key), sent(add), replied(add, "full"));
    expect(state.steering.drafts).toEqual({ [key]: draft });
    expect(state.steering.adds).toEqual({ [key]: { kind: "failed", result: "full" } });
  });

  it("宛先を替えると下書きが付いて行き、行き先の書きかけと、送っている物は動かさない", () => {
    const next = targetKey(other);
    const third = { loop: "k", lane: "r1/c" };
    const start = run(initialState(), drafted(key));
    expect(run(start, carried(item, other)).steering.drafts).toEqual({ [next]: draft });
    expect(run(start, carried(item, other), carried(other, third), carried(third, item)).steering.drafts).toEqual({
      [key]: draft,
    });
    expect(run(start, carried(item, item)).steering).toBe(start.steering);
    expect(run(start, drafted(next, blank), carried(item, other)).steering.drafts).toEqual({ [next]: draft });
    const kept = run(start, drafted(next));
    expect(run(kept, carried(item, other)).steering).toBe(kept.steering);
    expect(run(start, carried(third, other)).steering).toBe(start.steering);
    expect(run(initialState(), drafted(""), carried(null, item)).steering.drafts).toEqual({ [key]: draft });
    const busy = run(start, sent(add));
    expect(run(busy, carried(item, other)).steering).toBe(busy.steering);
    const target = run(start, sent({ kind: "steer", item: other, text: "" }));
    expect(run(target, carried(item, other)).steering).toBe(target.steering);
  });

  it("題は次の周どうしでだけ付いて行き、ほかの宛先へ替えると元の下書きに残る", () => {
    const next = { loop: "k", lane: ROUND_LANE };
    const later = { loop: "l", lane: ROUND_LANE };
    const full: SteerDraft = { title: "題", change: "字", criteria: "条件" };
    const left: SteerDraft = { title: "題", change: "", criteria: "" };
    const start = run(initialState(), drafted(targetKey(next), full));
    expect(run(start, carried(next, later)).steering.drafts).toEqual({ [targetKey(later)]: full });
    const spaced = run(start, drafted(targetKey(later), { ...blank, title: " " }));
    expect(run(spaced, carried(next, later)).steering.drafts).toEqual({ [targetKey(later)]: full });
    const moved = run(start, carried(next, item));
    expect(moved.steering.drafts).toEqual({ [targetKey(next)]: left, [key]: { ...full, title: "" } });
    expect(run(moved, carried(item, next)).steering.drafts).toEqual({ [targetKey(next)]: full });
    const titled = run(initialState(), drafted(targetKey(next), left));
    expect(run(titled, carried(next, item)).steering).toBe(titled.steering);
    expect(run(titled, drafted(targetKey(later), full), carried(later, next)).steering.drafts).toEqual({
      [targetKey(next)]: left,
      [targetKey(later)]: full,
    });
  });

  it("字が付いて行くと、行き先の届いた様子は消える", () => {
    const start = run(initialState(), drafted(key), sent(add), replied(add, "recorded"), drafted(targetKey(other)));
    expect(start.steering.adds).toEqual({ [key]: { kind: "added" } });
    expect(run(start, carried(other, item)).steering).toEqual({ drafts: { [key]: draft }, adds: {} });
  });

  it("取り消しの窓は、板が替わっても残り、取り消しが通ったら閉じる", () => {
    const opened = run(initialState(), { type: "cancelAsked", queued });
    const emptied = runningRound().loops.map((l) => (l.kind === "read" ? loopWith(l, { queued: [] }) : l));
    const board = boardWith(...emptied);
    const polled = run(opened, { type: "polled", at: NOW, outcome: { fetched: { kind: "ok", board }, detail: null } });
    expect(polled.canceling).toBe(queued);
    const sending = run(polled, sent(cancel));
    expect(run(sending, replied(cancel, "gone")).canceling).toBe(queued);
    expect(run(sending, replied({ ...cancel, name: "m.md" }, "recorded")).canceling).toBe(queued);
    expect(run(sending, replied(add, "recorded")).canceling).toBe(queued);
    const done = run(sending, replied(cancel, "recorded"));
    expect(done.canceling).toBeNull();
    expect(done.steering.adds).toEqual({});
    expect(run(opened, to(progress)).canceling).toBeNull();
    expect(run(initialState(), replied(cancel, "recorded")).canceling).toBeNull();
  });

  it("窓を閉じると取り消しの失敗を忘れ、送っている物は残す", () => {
    const close: ScreenAction = { type: "cancelAsked", queued: null };
    const opened = run(initialState(), { type: "cancelAsked", queued });
    const failed = run(opened, sent(cancel), replied(cancel, "gone"), sent(add));
    expect(Object.keys(run(failed, close).steering.adds)).toEqual([key]);
    const sending = run(opened, sent(cancel), close);
    expect(Object.values(sending.steering.adds)).toEqual([{ kind: "sending" }]);
    const idle = initialState();
    expect(run(idle, close).steering).toBe(idle.steering);
  });
});

describe("送る手順", () => {
  const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
  const board = runningRound();

  function session(reply: SteerResult | Promise<SteerResult>, source = fakeSource([{ kind: "ok", board }])) {
    const steers = fakeSteerSink(reply);
    const prefs = fakePrefs();
    const made = boardSession({
      source,
      clock: fakeClock(NOW),
      prefs,
      notifier: fakeNotifier(),
      urlHash: fakeLocation(formatRoute(steer(item))),
      answers: fakeAnswerSink(),
      changes: fakeChangeSink(),
      steers,
      talks: fakeTalkSink(),
      language: fakeLanguage(),
    });
    const actions: ScreenAction[] = [];
    const dispatch = (action: ScreenAction): void => {
      actions.push(action);
    };
    return { made, steers, prefs, source, actions, dispatch, types: () => actions.map((a) => a.type) };
  }

  it("送って、板を読み直してから返りを知らせ、同じ宛先を送っている間は呼ばない", async () => {
    const given = session("recorded");
    given.made.add(given.dispatch, add);
    given.made.add(given.dispatch, add);
    await settle();
    expect(given.steers.added).toEqual([add]);
    expect(given.types()).toEqual(["addSent", "polled", "addReplied"]);
    given.made.add(given.dispatch, add);
    await settle();
    expect(given.steers.added).toHaveLength(2);
  });

  it("応答が無ければ読み直さず、口が投げたら failed にする", async () => {
    const lost = session("unreachable");
    lost.made.add(lost.dispatch, add);
    await settle();
    expect(lost.types()).toEqual(["addSent", "addReplied"]);
    const thrown = session(Promise.reject(new Error("x")));
    thrown.made.add(thrown.dispatch, add);
    await settle();
    expect(thrown.actions.at(-1)).toEqual({ type: "addReplied", addition: add, result: "failed" });
  });

  it("読み直しが投げても、返りは知らせ、次も送れる", async () => {
    const given = session("recorded");
    const thrown = (action: ScreenAction): void => {
      if (action.type === "polled") {
        throw new Error("x");
      }
      given.dispatch(action);
    };
    given.made.add(thrown, add);
    await settle();
    expect(given.types()).toEqual(["addSent", "addReplied"]);
    given.made.add(given.dispatch, add);
    await settle();
    expect(given.steers.added).toHaveLength(2);
  });

  it("下書きの控えは、開いた時点の状態にし、保存の口へ渡す", () => {
    const given = session("recorded");
    given.made.keepSteers({ [key]: draft });
    expect(given.made.opening().steering).toEqual({ drafts: { [key]: draft }, adds: {} });
  });
});

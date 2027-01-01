import { describe, expect, it } from "vitest";
import { type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { type BoardPorts, boardSession } from "@/application/use-cases/board-session.use-case";
import { readOrder } from "@/application/use-cases/poll-board.use-case";
import { FreeText } from "@/contract/free-text";
import { parseMake } from "@/contract/loop-board.schema";
import { detailKey, openDetail } from "@/domain/open-detail";
import { POLL_BASE_MS } from "@/domain/poll-delay";
import type { BoardFetch, DetailFetch, PullFetch, PullsFetch } from "@/domain/poll-plan";
import { formatRoute } from "@/domain/route";
import type { SendRequest } from "@/domain/sending";
import readyMake from "../fixtures/ready.make.json";
import { boardOf, detailOf, loopOf, NOW, themePullsOf } from "../support/boards";
import {
  FAKE_ALERT_TEXT,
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
const restart: SendRequest = { kind: "restart" };
const KEY = loopOf("scene1").key;
const pending = (): Promise<never> => new Promise<never>(() => undefined);

function ports() {
  return {
    source: fakeSource([{ kind: "ok", board: boardOf("scene1") }]),
    clock: fakeClock(NOW),
    prefs: fakePrefs(),
    notifier: fakeNotifier(),
    urlHash: fakeLocation(`#loop=${KEY}`),
    answers: fakeAnswerSink("recorded", true),
    changes: fakeChangeSink(),
    steers: fakeSteerSink(),
    talks: fakeTalkSink(),
    language: fakeLanguage(),
  };
}

/** 手順を始め、状態を reducer で回す。止める前に決まった数の取りに行きを終える */
function started(given: BoardPorts) {
  const session = boardSession(given);
  let state: ScreenState = session.opening();
  const actions: ScreenAction[] = [];
  const ticks: number[] = [];
  const dispatch = (action: ScreenAction): void => {
    actions.push(action);
    state = screenReducer(state, action);
  };
  let polls = 0;
  const stop = session.start(
    (action) => {
      dispatch(action);
      if (action.type === "polled") {
        polls += 1;
        if (polls === 3) {
          stop();
        }
      }
    },
    () => state,
    (now) => ticks.push(now),
    () => FAKE_ALERT_TEXT,
  );
  return { session, dispatch, stop, actions, ticks, state: () => state };
}

describe("画面の根の手順", () => {
  it("開いた時点の URL・許可・合言葉を状態にする", () => {
    const state = boardSession(ports()).opening();
    expect(state).toMatchObject({
      route: { scope: { kind: "loop", key: KEY }, item: null },
      alerts: "granted",
      answering: true,
    });
  });

  it("残した下書きを開いた時点の状態にし、下書きは保存の口へ渡す", () => {
    const given = ports();
    const drafts = { k: { choice: "a", text: "字" } };
    boardSession(given).keepDrafts(drafts);
    expect(given.prefs.readDrafts()).toEqual(drafts);
    expect(boardSession(given).opening().sending.drafts).toEqual(drafts);
  });

  it("閉じたプロジェクトを開いた時点の状態にし、開閉は保存の口へ渡す", () => {
    const given = ports();
    boardSession(given).keepClosed(["p"]);
    expect(boardSession(given).opening().closed).toEqual(["p"]);
  });

  it("取る → 状態に入れる → 待つ、を止めるまで繰り返し、時刻も知らせる", async () => {
    const given = ports();
    const run = started(given);
    await settle();
    expect(given.source.asked()).toBe(3);
    expect(given.clock.waits).toContain(POLL_BASE_MS);
    expect(run.state().load).toBe("ok");
    expect(run.ticks.length).toBeGreaterThan(0);
  });

  it("新しい番が来たら通知し、控えを残し、押されたらそのループを開く", async () => {
    const given = {
      ...ports(),
      source: fakeSource([
        { kind: "ok", board: boardOf("scene1") },
        { kind: "ok", board: boardOf("scene2") },
      ]),
    };
    started(given);
    await settle();
    expect(given.notifier.shown).toEqual([
      { title: "題", body: `${String(loopOf("scene1").name)}:3`, tag: given.notifier.shown[0]?.tag },
    ]);
    expect(given.prefs.alerted.get(KEY)).toHaveLength(3);
    given.notifier.open(0);
    expect(given.urlHash.pushed).toEqual([`#loop=${KEY}`]);
  });

  it("許可が無ければ通知せず、控えも残さない", async () => {
    const given = {
      ...ports(),
      notifier: fakeNotifier("default"),
      source: fakeSource([
        { kind: "ok", board: boardOf("scene1") },
        { kind: "ok", board: boardOf("scene2") },
      ]),
    };
    started(given);
    await settle();
    expect(given.notifier.shown).toEqual([]);
    expect(given.prefs.alerted.size).toBe(0);
  });

  it("URL の変化を状態にし、Esc は開いた引き出しだけを閉じる。止めた後は聞かない", () => {
    const given = { ...ports(), source: { ...ports().source, fetchBoard: pending } };
    const run = started(given);
    given.urlHash.escape();
    expect(given.urlHash.pushed).toEqual([]);
    run.session.go({ scope: { kind: "loop", key: KEY }, item: { loop: KEY, lane: "round" } });
    expect(run.state().route.item).toEqual({ loop: KEY, lane: "round" });
    given.urlHash.escape();
    expect(run.state().route.item).toBeNull();
    run.stop();
    given.urlHash.change("#loop=2");
    expect(run.state().route.scope).toEqual({ kind: "loop", key: KEY });
  });

  it("手順が投げたら止める", async () => {
    const failing = (): Promise<BoardFetch> => Promise.reject(new Error("x"));
    const given = { ...ports(), source: { ...ports().source, fetchBoard: failing } };
    started(given);
    await settle();
    expect(given.clock.waits.filter((ms) => ms === POLL_BASE_MS)).toEqual([]);
  });

  const opened = (lane: string): string =>
    formatRoute({ scope: { kind: "loop", key: KEY }, item: { loop: KEY, lane } });

  /** 間合いの来ない手順。時刻の知らせも回らないので、待てる */
  const unpolled = () => {
    const given = ports();
    return { ...given, clock: { ...given.clock, wait: pending }, source: { ...given.source, fetchBoard: pending } };
  };

  /** 画面の根と同じく、開く中身が替わったときだけ読みの手順を呼ぶ */
  const screen = (given: BoardPorts) => {
    const run = started(given);
    let shown = detailKey(run.state().detail);
    const to = (hash: string, urlHash: ReturnType<typeof fakeLocation>): void => {
      urlHash.change(hash);
      const next = detailKey(run.state().detail);
      if (next !== shown) {
        shown = next;
        run.session.read(run.dispatch, run.state().detail);
      }
    };
    return { ...run, to };
  };

  it("開いたら次の回を待たずに中身だけを取り、駅だけの移りと周の対応待ちでは取らない", async () => {
    const given = unpolled();
    const run = screen(given);
    const to = (hash: string) => run.to(hash, given.urlHash);
    to(opened("r1/a"));
    await settle();
    expect(given.source.themed).toEqual([{ loop: KEY, lane: "r1/a" }]);
    expect(run.state().detail?.theme.load).toBe("ok");
    to(`${opened("r1/a")}&at=2`);
    to(opened("round"));
    to(`#loop=${KEY}`);
    await settle();
    expect(given.source.themed).toHaveLength(1);
    expect(given.source.pulledFor).toEqual([]);
    to(opened("r1/b"));
    await settle();
    expect(given.source.themed).toHaveLength(2);
    run.stop();
  });

  it("中身を取る口が投げたら、手順を止める", async () => {
    const given = unpolled();
    const source = { ...given.source, fetchTheme: () => Promise.reject(new Error("x")) };
    const run = screen({ ...given, source });
    run.to(opened("r1/a"), given.urlHash);
    await settle();
    expect(run.state().detail?.theme.load).toBe("loading");
    run.stop();
  });

  it("完了の画面で開いた要求は PR の中身も取り、移った後に着いた物は捨てる", async () => {
    const given = unpolled();
    const run = screen(given);
    run.to(`${opened("r1/a")}&view=done`, given.urlHash);
    run.to(`${opened("r1/b")}&view=done`, given.urlHash);
    await settle();
    expect(given.source.pulledFor.map((i) => i.lane)).toEqual(["r1/a", "r1/b"]);
    expect(run.state().detail).toMatchObject({ item: { lane: "r1/b" }, pulls: { load: "failed" } });
    run.stop();
  });

  /** 時刻を進める順を1本にする。PR の手順は1秒ずつ、板の読みは止めておく */
  const pulling = (hash: string, fetchPulls?: () => Promise<PullsFetch>) => {
    const base = ports();
    const clock = fakeClock(NOW);
    const waits: (() => void)[] = [];
    const given = {
      ...base,
      urlHash: fakeLocation(hash),
      clock: {
        ...clock,
        wait: (ms: number) =>
          new Promise<void>((done) => {
            waits.push(() => {
              done(clock.wait(ms));
            });
          }),
      },
      source: { ...base.source, fetchBoard: pending, ...(fetchPulls === undefined ? {} : { fetchPulls }) },
    };
    const run = started(given);
    const pass = async (seconds: number): Promise<void> => {
      for (let i = 0; i < seconds; i += 1) {
        for (const release of waits.splice(0)) {
          release();
        }
        await settle();
      }
    };
    return { given, run, pass, clock };
  };

  const batch = (endedAt: number | null): PullsFetch => ({
    kind: "ok",
    pulls: {
      schema: 2,
      pulls: [],
      unknown: [],
      canMerge: true,
      merging: { id: 1, phase: "merging", items: [], endedAt },
    },
  });

  it("まとめてマージの間は画面によらず1秒ごと、終わった次の回にもう1回読み、その後は元の間合い。隠れている間は読まない", async () => {
    let answer = batch(null);
    let reads = 0;
    const { given, run, pass } = pulling(`#loop=${KEY}`, () => {
      reads += 1;
      return Promise.resolve(answer);
    });
    await pass(2);
    const before = reads;
    await pass(3);
    expect(reads).toBe(before + 3);
    given.urlHash.show(false);
    await pass(3);
    expect(reads).toBe(before + 3);
    given.urlHash.show(true);
    await pass(1);
    expect(reads).toBe(before + 4);
    answer = batch(NOW);
    await pass(1);
    expect(reads).toBe(before + 5);
    await pass(1);
    expect(reads).toBe(before + 6);
    await pass(10);
    expect(reads).toBe(before + 6);
    run.stop();
    await pass(1);
  });

  it("後で始めた読みより遅れて返った PR の一覧は入れない", async () => {
    const answers: ((fetched: PullsFetch) => void)[] = [];
    const { run, pass } = pulling(`#loop=${KEY}`, () => new Promise<PullsFetch>((resolve) => answers.push(resolve)));
    run.session.change(run.dispatch, { kind: "merge", targets: [] });
    await settle();
    answers[1]?.({ kind: "badShape" });
    await settle();
    answers[0]?.({ kind: "newerSchema" });
    await settle();
    expect(run.actions.filter((a) => a.type === "pulled")).toEqual([{ type: "pulled", fetched: { kind: "badShape" } }]);
    run.stop();
    await pass(1);
  });

  it("PR の一覧は、板の読みを待たずに読む", async () => {
    const { given, run, pass } = pulling(`#loop=${KEY}`);
    expect(run.state().load).toBe("loading");
    await settle();
    expect(given.source.pulled()).toBe(1);
    expect(run.actions.filter((a) => a.type === "pulled")).toHaveLength(1);
    run.stop();
    await pass(1);
  });

  it("進捗では60秒、完了では20秒ごとに読み、完了に替わったら間合いを待たずに読む", async () => {
    for (const [hash, seconds] of [
      [`#loop=${KEY}`, 60],
      [`#loop=${KEY}&view=done`, 20],
    ] as const) {
      const { given, run, pass } = pulling(hash);
      await settle();
      const before = given.source.pulled();
      await pass(seconds / 4);
      expect(given.source.pulled()).toBe(before);
      await pass(seconds);
      expect(given.source.pulled()).toBeGreaterThan(before);
      run.stop();
      await pass(1);
    }
    const { given, run, pass } = pulling(`#loop=${KEY}`);
    await settle();
    given.urlHash.change(`#loop=${KEY}&view=done`);
    await pass(2);
    expect(given.source.pulled()).toBe(2);
    run.stop();
    await pass(1);
  });

  it("始める前に中身の読みが投げても、何も起こさない", async () => {
    const given = ports();
    const source = { ...given.source, fetchTheme: () => Promise.reject(new Error("x")) };
    const actions: ScreenAction[] = [];
    boardSession({ ...given, source }).read((a) => actions.push(a), openDetail({ loop: KEY, lane: "r1/a" }, false));
    await settle();
    expect(actions).toEqual([]);
  });

  it("完了の画面で送った後は、板と theme を取り直す", async () => {
    const given = { ...ports(), urlHash: fakeLocation(`${opened("r1/a")}&view=done`) };
    const actions: ScreenAction[] = [];
    boardSession(given).send((a) => actions.push(a), KEY, restart);
    await settle();
    expect(given.source.themed).toEqual([{ loop: KEY, lane: "r1/a" }]);
    expect(given.source.pulledFor).toEqual([]);
    expect(actions.find((a) => a.type === "polled")?.outcome.detail).toMatchObject({ pulls: null });
  });

  const done = (lane: string): string => `${opened(lane)}&view=done`;

  it("PR の中身が返らなくても、板と一覧は出る", async () => {
    const given = { ...ports(), urlHash: fakeLocation(done("r1/a")) };
    const run = started({ ...given, source: { ...given.source, fetchThemePulls: pending } });
    await settle();
    expect(run.state().load).toBe("ok");
    expect(run.state().detail?.theme.load).toBe("ok");
    expect(run.actions.filter((a) => a.type === "pulled")).toHaveLength(1);
    run.stop();
  });

  it("一覧が返らなくても、PR の中身は入る", async () => {
    const given = { ...ports(), urlHash: fakeLocation(done("r1/a")) };
    const run = started({ ...given, source: { ...given.source, fetchPulls: pending } });
    await settle();
    expect(run.state().detail?.pulls?.load).toBe("failed");
    run.stop();
  });

  it("完了の画面では、PR の中身も一覧と同じ間合いで読む", async () => {
    const { given, run, pass } = pulling(done("r1/a"));
    await settle();
    expect(given.source.pulledFor).toHaveLength(1);
    await pass(12);
    expect(given.source.pulledFor).toHaveLength(2);
    expect(given.source.pulled()).toBe(2);
    run.stop();
    await pass(1);
  });

  it("隠れている間は GitHub に聞かず、見えるようになって間合いが過ぎていればすぐ読む", async () => {
    const { given, run, pass } = pulling(done("r1/a"));
    await settle();
    given.urlHash.show(false);
    await pass(60);
    run.session.read(run.dispatch, run.state().detail);
    await settle();
    expect([given.source.pulled(), given.source.pulledFor.length]).toEqual([1, 1]);
    given.urlHash.show(true);
    await pass(1);
    expect([given.source.pulled(), given.source.pulledFor.length]).toEqual([2, 2]);
    run.stop();
    await pass(1);
  });

  it("隠れていても、通知のために板は読み続ける", async () => {
    const given = { ...ports(), urlHash: fakeLocation(done("r1/a")) };
    given.urlHash.show(false);
    const run = started(given);
    await settle();
    expect(given.source.asked()).toBe(3);
    expect([given.source.pulled(), given.source.pulledFor.length]).toEqual([0, 0]);
    run.stop();
  });

  it("板を待つ間に新しい中身が入ったら、先に返っていた古い中身で上書きしない", async () => {
    const boards: ((fetched: BoardFetch) => void)[] = [];
    const themes: ((fetched: DetailFetch) => void)[] = [];
    const given = { ...ports(), urlHash: fakeLocation(opened("r1/a")) };
    const source = {
      ...given.source,
      fetchBoard: (): Promise<BoardFetch> => new Promise((resolve) => boards.push(resolve)),
      fetchTheme: (): Promise<DetailFetch> => new Promise((resolve) => themes.push(resolve)),
    };
    const run = screen({ ...given, clock: { ...given.clock, wait: pending }, source });
    themes[0]?.({ kind: "ok", detail: detailOf("returned") });
    await settle();
    run.to(opened("r1/b"), given.urlHash);
    run.to(opened("r1/a"), given.urlHash);
    themes[2]?.({ kind: "ok", detail: detailOf("asking") });
    await settle();
    expect(run.state().detail?.theme.data).toEqual(detailOf("asking"));
    boards[0]?.({ kind: "ok", board: boardOf("scene1") });
    await settle();
    run.stop();
    expect(run.state().load).toBe("ok");
    expect(run.state().detail?.theme.data).toEqual(detailOf("asking"));
  });

  it("前に始めた PR の読みが後から返っても、後から始めた読みの中身が残る", async () => {
    const answers: ((fetched: PullFetch) => void)[] = [];
    const fetchThemePulls = (): Promise<PullFetch> => new Promise((resolve) => answers.push(resolve));
    const given = ports();
    const run = screen({
      ...given,
      clock: { ...given.clock, wait: pending },
      source: { ...given.source, fetchThemePulls },
    });
    run.to(done("r1/a"), given.urlHash);
    run.to(done("r1/b"), given.urlHash);
    run.to(done("r1/a"), given.urlHash);
    answers[2]?.({ kind: "ok", pulls: themePullsOf() });
    await settle();
    answers[0]?.({ kind: "badShape" });
    await settle();
    run.stop();
    expect(run.state().detail?.pulls).toEqual({ load: "ok", data: themePullsOf() });
  });

  it("URL で開いている要求の中身を、毎回の読みで一緒に入れる", async () => {
    const given = { ...ports(), urlHash: fakeLocation(opened("r1/a")) };
    const run = started(given);
    await settle();
    expect(given.source.themed).toHaveLength(3);
    const polls = run.actions.filter((a) => a.type === "polled");
    expect(polls.map((a) => a.outcome.detail?.theme?.kind)).toEqual(["ok", "ok", "ok"]);
  });

  it("周の対応待ちを開いていても、中身の口は呼ばない", async () => {
    const given = { ...ports(), urlHash: fakeLocation(opened("round")) };
    started(given);
    await settle();
    expect(given.source.themed).toEqual([]);
  });

  it("送った後の読み直しで、中身も取り直す", async () => {
    const given = { ...ports(), urlHash: fakeLocation(opened("r1/a")) };
    const actions: ScreenAction[] = [];
    boardSession(given).send((a) => actions.push(a), KEY, restart);
    await settle();
    expect(given.source.themed).toEqual([{ loop: KEY, lane: "r1/a" }]);
    expect(actions.find((a) => a.type === "polled")?.outcome.detail?.theme?.kind).toBe("ok");
  });

  it("前に始めた中身の読みが後から返っても、後から始めた読みの中身が残る", async () => {
    const answers: ((fetched: DetailFetch) => void)[] = [];
    const fetchTheme = (): Promise<DetailFetch> => new Promise((resolve) => answers.push(resolve));
    const given = ports();
    const source = { ...given.source, fetchTheme };
    const run = screen({ ...given, clock: { ...given.clock, wait: pending }, source });
    await settle();
    run.to(opened("r1/a"), given.urlHash);
    run.session.send(run.dispatch, KEY, restart);
    await settle();
    expect(answers).toHaveLength(2);
    const [older, newer] = answers;
    newer?.({ kind: "ok", detail: detailOf("asking") });
    await settle();
    older?.({ kind: "ok", detail: detailOf("returned") });
    await settle();
    run.stop();
    expect(run.state().detail?.theme.data).toEqual(detailOf("asking"));
  });

  it("許可を求めた結果を知らせ、投げても今の状態を知らせる", async () => {
    const granted = { ...ports(), notifier: fakeNotifier("default", "granted") };
    const actions: ScreenAction[] = [];
    boardSession(granted).askAlerts((a) => actions.push(a));
    const throwing = {
      ...ports(),
      notifier: { ...fakeNotifier("denied"), request: () => Promise.reject(new Error("x")) },
    };
    boardSession(throwing).askAlerts((a) => actions.push(a));
    await settle();
    expect(actions).toEqual([
      { type: "alertsChanged", permission: "granted" },
      { type: "alertsChanged", permission: "denied" },
    ]);
  });

  it("送っている間の同じ操作は口を呼ばず、返った後はまた送れる", async () => {
    const given = ports();
    const session = boardSession(given);
    const actions: ScreenAction[] = [];
    const dispatch = (a: ScreenAction): void => {
      actions.push(a);
    };
    session.send(dispatch, "1", restart);
    session.send(dispatch, "1", restart);
    expect(given.answers.sent).toHaveLength(1);
    await settle();
    session.send(dispatch, "1", restart);
    expect(given.answers.sent).toHaveLength(2);
    await settle();
    expect(actions.map((a) => a.type)).toEqual(["sent", "polled", "replied", "sent", "polled", "replied"]);
  });

  it("口が投げたら送れなかったとする。知らせが投げても次は送れる", async () => {
    const given = { ...ports(), answers: { enabled: () => true, send: () => Promise.reject(new Error("x")) } };
    const session = boardSession(given);
    const results: string[] = [];
    session.send(
      (a) => {
        if (a.type === "replied") {
          results.push(a.result);
          throw new Error("x");
        }
      },
      "1",
      restart,
    );
    await settle();
    session.send((a) => results.push(a.type), "1", restart);
    expect(results).toEqual(["failed", "sent"]);
  });

  it("記録できたときと番が終わっていたときは読み直してから返りを知らせ、ほかは読み直さない", async () => {
    for (const [result, types] of [
      ["gone", ["sent", "polled", "replied"]],
      ["busy", ["sent", "replied"]],
    ] as const) {
      const given = { ...ports(), answers: fakeAnswerSink(result, true) };
      const actions: ScreenAction[] = [];
      boardSession(given).send((a) => actions.push(a), KEY, restart);
      await settle();
      expect(actions.map((a) => a.type)).toEqual(types);
    }
  });

  it("返る順が入れ替わっても、後から始めた読みの中身が残る", async () => {
    const answers: ((fetched: BoardFetch) => void)[] = [];
    const fetchBoard = (): Promise<BoardFetch> => new Promise((resolve) => answers.push(resolve));
    const clock = { ...fakeClock(NOW), wait: () => new Promise<void>(() => undefined) };
    const run = started({ ...ports(), clock, source: { ...ports().source, fetchBoard } });
    run.session.send(run.dispatch, KEY, restart);
    await settle();
    expect(answers).toHaveLength(2);
    const [older, newer] = answers;
    newer?.({ kind: "ok", board: boardOf("scene2") });
    await settle();
    older?.({ kind: "ok", board: boardOf("scene1") });
    await settle();
    run.stop();
    expect(run.state().board).toEqual(boardOf("scene2"));
  });

  it("前に始めた読みが後から返っても、その中の問いは通知しない", async () => {
    const answers: ((fetched: BoardFetch) => void)[] = [];
    const fetchBoard = (): Promise<BoardFetch> => new Promise((resolve) => answers.push(resolve));
    let waited = false;
    const wait = (ms: number): Promise<void> => {
      if (ms !== POLL_BASE_MS || waited) {
        return new Promise<void>(() => undefined);
      }
      waited = true;
      return Promise.resolve();
    };
    const given = { ...ports(), clock: { ...fakeClock(NOW), wait }, source: { ...ports().source, fetchBoard } };
    const run = started(given);
    answers[0]?.({ kind: "ok", board: boardOf("scene1") });
    await settle();
    run.session.send(run.dispatch, KEY, restart);
    await settle();
    expect(answers).toHaveLength(3);
    const [, older, newer] = answers;
    newer?.({ kind: "ok", board: boardOf("scene1") });
    await settle();
    older?.({ kind: "ok", board: boardOf("scene2") });
    await settle();
    run.stop();
    expect(given.notifier.shown).toEqual([]);
    expect(run.state().board).toEqual(boardOf("scene1"));
  });

  it("送った後の読み直しが、後から始めた定期の読みより遅れて返ったら捨て、返りは知らせる", async () => {
    const answers: ((fetched: BoardFetch) => void)[] = [];
    const fetchBoard = (): Promise<BoardFetch> => new Promise((resolve) => answers.push(resolve));
    let next: () => void = () => undefined;
    const wait = (ms: number): Promise<void> =>
      new Promise((resolve) => {
        next = ms === POLL_BASE_MS ? resolve : next;
      });
    const run = started({ ...ports(), clock: { ...fakeClock(NOW), wait }, source: { ...ports().source, fetchBoard } });
    run.session.send(run.dispatch, KEY, restart);
    await settle();
    answers[0]?.({ kind: "ok", board: boardOf("scene1") });
    await settle();
    next();
    await settle();
    expect(answers).toHaveLength(3);
    const [, older, newer] = answers;
    newer?.({ kind: "ok", board: boardOf("scene2") });
    await settle();
    older?.({ kind: "ok", board: boardOf("scene1") });
    await settle();
    run.stop();
    expect(run.state().board).toEqual(boardOf("scene2"));
    expect(run.actions.at(-1)).toMatchObject({ type: "replied", result: "recorded" });
  });

  it("送った引き出しを、返りに添える", async () => {
    const actions: ScreenAction[] = [];
    boardSession(ports()).send((a) => actions.push(a), KEY, restart, { loop: KEY, lane: "r1/a" });
    await settle();
    expect(actions.at(-1)).toMatchObject({ type: "replied", item: JSON.stringify([KEY, "r1/a"]) });
  });

  it("読み込み直し・時刻・時差は口をそのまま通す", () => {
    const given = ports();
    const session = boardSession(given);
    session.reload();
    expect(given.urlHash.reloaded()).toBe(1);
    expect(session.now()).toBe(NOW);
    expect(session.offsetMinutes()).toBe(540);
  });
});

describe("画面の言語の切り替え", () => {
  it("選んだ言語を状態に入れて読み直し、読み直した字を入れられなければ手順を止める", async () => {
    const waiting: (() => void)[] = [];
    const given = {
      ...ports(),
      clock: { ...fakeClock(NOW), wait: () => new Promise<void>((resolve) => waiting.push(resolve)) },
    };
    const run = started(given);
    await settle();
    const asked = given.source.asked();
    run.session.chooseLanguage(run.dispatch, "en");
    await settle();
    expect(given.language.chosen).toEqual(["en"]);
    expect(run.state().language).toBe("en");
    expect(given.source.asked()).toBe(asked + 1);
    run.session.chooseLanguage((action) => {
      if (action.type === "polled") {
        throw new Error("x");
      }
    }, "ja");
    await settle();
    const halted = given.source.asked();
    for (const go of waiting.splice(0)) {
      go();
    }
    await settle();
    expect(given.source.asked()).toBe(halted);
  });

  it("切り替える前に始めた板と要求の読みは、後から届いても使わない", async () => {
    const boards: ((fetched: BoardFetch) => void)[] = [];
    const themes: ((fetched: DetailFetch) => void)[] = [];
    const given = ports();
    const lane = loopOf("scene2").themes[0]?.lane ?? "";
    const run = started({
      ...given,
      clock: { ...fakeClock(NOW), wait: pending },
      urlHash: fakeLocation(formatRoute({ scope: { kind: "all" }, item: { loop: KEY, lane } })),
      source: {
        ...given.source,
        fetchBoard: () => new Promise((resolve) => boards.push(resolve)),
        fetchTheme: () => new Promise((resolve) => themes.push(resolve)),
      },
    });
    await settle();
    run.session.read(run.dispatch, run.state().detail);
    run.session.chooseLanguage(run.dispatch, "en");
    await settle();
    expect([boards.length, themes.length]).toEqual([2, 3]);
    boards[0]?.({ kind: "ok", board: boardOf("scene1") });
    for (const reply of themes.slice(0, 2)) {
      reply({ kind: "ok", detail: detailOf("returned") });
    }
    await settle();
    expect([run.state().board, run.state().detail?.theme.data]).toEqual([null, null]);
    boards[1]?.({ kind: "ok", board: boardOf("scene2") });
    themes[2]?.({ kind: "ok", detail: detailOf("asking") });
    await settle();
    run.stop();
    expect(run.state().board).toEqual(boardOf("scene2"));
    expect(run.state().detail?.theme.data).toEqual(detailOf("asking"));
  });
});

describe("読みの順番", () => {
  const reached: BoardFetch = { kind: "badShape" };

  it("使った物と同じ順と後の順は使い、前に始めた読みは捨てる", () => {
    const reads = readOrder();
    const [first, second] = [reads.begin(), reads.begin()];
    expect(reads.admits(second, reached)).toBe(true);
    expect(reads.admits(second, reached)).toBe(true);
    expect(reads.admits(first, reached)).toBe(false);
    expect(reads.admits(first, { kind: "failed" })).toBe(false);
    expect(reads.admits(reads.begin(), reached)).toBe(true);
  });

  it("書いた後は、それまでに始めた読みを捨て、次に始めた読みから使う", () => {
    const reads = readOrder();
    const before = reads.begin();
    reads.expire();
    expect(reads.admits(before, reached)).toBe(false);
    expect(reads.admits(before, { kind: "failed" })).toBe(false);
    expect(reads.admits(reads.begin(), reached)).toBe(true);
  });

  it("届かない回は使うが、順番を進めない", () => {
    const reads = readOrder();
    const [first, second] = [reads.begin(), reads.begin()];
    expect(reads.admits(second, { kind: "failed" })).toBe(true);
    expect(reads.admits(first, reached)).toBe(true);
  });
});

describe("解説動画の手順", () => {
  it("開いた要求の様子を読み、送る操作は口へ渡す", async () => {
    const given = ports();
    const item = { loop: KEY, lane: "r1/a" };
    const session = boardSession({ ...given, urlHash: fakeLocation(`#loop=${KEY}&view=done&item=r1%2Fa`) });
    const actions: ScreenAction[] = [];
    const dispatch = (action: ScreenAction): void => {
      actions.push(action);
    };
    session.watchVideo(dispatch, item);
    session.video(dispatch, { act: "cancel", item, number: 1, pick: "ab" });
    await settle();
    expect(given.changes.videoAsked).toHaveLength(1);
    expect(actions.map((action) => action.type)).toContain("videoAsked");
  });

  it("様子を入れる先が投げたら、取りに行きを止める", async () => {
    const given = ports();
    const item = { loop: KEY, lane: "r1/a" };
    const session = boardSession({ ...given, urlHash: fakeLocation(`#loop=${KEY}&view=done&item=r1%2Fa`) });
    session.watchVideo(() => {
      throw new Error("x");
    }, item);
    await settle();
    expect(given.source.videosFor).toHaveLength(1);
  });
});

describe("解説動画の様子", () => {
  const open = `#item=a&in=k&view=done`;

  it("完了の画面で要求を開いている間だけ読み、付けた後と作る操作の後も読み直す", async () => {
    const given = ports();
    const source = fakeSource([], undefined, undefined, undefined, undefined, [{ kind: "ok", jobs: [] }]);
    const session = boardSession({ ...given, source, urlHash: fakeLocation(open) });
    const actions: ScreenAction[] = [];
    const dispatch = (action: ScreenAction): void => {
      actions.push(action);
    };
    const item = { loop: "k", lane: "a" };
    session.read(dispatch, openDetail(item, true));
    session.read(dispatch, openDetail(item, false));
    expect(source.made()).toBe(1);
    session.make(dispatch, { act: "stop", item, id: "n" });
    await new Promise((resolve) => setTimeout(resolve, 0));
    session.make(dispatch, {
      act: "stop",
      item,
      id: "n",
      follow: { act: "chooseMade", item, number: 1, repo: "o/r", replacing: false, id: "m" },
    });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(source.made()).toBe(3);
    expect(actions.map((action) => action.type)).toContain("videoAsked");
  });

  it("付ける作業が終わると読み直し、入れる所で投げても止まる", async () => {
    const given = ports();
    const item = { loop: "k", lane: "a" };
    const job = {
      number: 1,
      turn: 1,
      act: "attach",
      result: "",
      others: "",
      refused: "",
      said: new FreeText(""),
    } as const;
    const jobs = [true, false].map((working) => ({ kind: "ok" as const, jobs: [{ ...job, working }] }));
    const made = parseMake(readyMake);
    const source = fakeSource([], undefined, undefined, undefined, undefined, jobs, made);
    const session = boardSession({ ...given, source, urlHash: fakeLocation(open) });
    let heard = 0;
    const dispatch = (action: ScreenAction): void => {
      if (action.type === "makeHeard") {
        heard += 1;
        throw new Error("x");
      }
    };
    session.watchVideo(dispatch, item);
    session.read(dispatch, openDetail(item, true));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(heard).toBeGreaterThan(0);
  });
});

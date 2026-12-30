import { describe, expect, it } from "vitest";
import type { TalkSink } from "@/application/ports/talk-sink.port";
import { initialState, type ScreenAction, screenReducer } from "@/application/screen-state";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import { type Flights, sayTalk, stopTalk } from "@/application/use-cases/talk.use-case";
import type { TalkReply } from "@/contract/loop-board.types";
import { targetKey } from "@/domain/steering";
import { askOf, EMPTY_TALK, type TalkAsk } from "@/domain/talk";
import { NOW } from "../support/boards";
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
const key = targetKey(item);
const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
const said = (say: string): TalkReply => ({ kind: "said", say, draft: { title: "", change: "c", criteria: [] } });
const failed: TalkReply = { kind: "lost", result: "failed", why: null };

/** 本物の reducer で状態を回す。書いてから、画面の値と同じ送る物で送る */
function desk() {
  const sink = fakeTalkSink();
  const flying: Flights = new Map();
  let state = initialState();
  const dispatch = (action: ScreenAction): void => {
    state = screenReducer(state, action);
  };
  const send = (input: string, port: TalkSink = sink): TalkAsk => {
    dispatch({ type: "talkTyped", key, input });
    const ask = askOf({ steering: state.steering, talk: state.talk }, item);
    if (ask === null) {
      throw new Error("送れない");
    }
    sayTalk(port, flying, dispatch, ask);
    return ask;
  };
  const stop = (): void => {
    stopTalk(flying, dispatch, key);
  };
  const lines = () => (state.talk.talks[key]?.lines ?? []).map((line) => line.text);
  return { sink, flying, dispatch, send, stop, lines, state: () => state };
}

describe("会話の手順", () => {
  it("送って返りを知らせる。返りが来るまで二重に送らない", async () => {
    const given = desk();
    const ask = given.send("問い");
    expect(given.state().talk.waits[key]).toEqual({ kind: "waiting" });
    sayTalk(given.sink, given.flying, given.dispatch, ask);
    expect(given.sink.asked).toEqual([ask]);
    given.sink.reply(0, said("答え"));
    await settle();
    expect(given.lines()).toEqual(["問い", "答え"]);
    expect(given.flying.size).toBe(0);
    given.send("次");
    expect(given.sink.asked).toHaveLength(2);
  });

  it("やめると口を止め、後から届いた返りは捨てる", async () => {
    const given = desk();
    given.send("問い");
    given.stop();
    expect(given.sink.stopped).toEqual([0]);
    given.sink.reply(0, said("遅い"));
    await settle();
    expect(given.lines()).toEqual([]);
    expect(given.state().talk.talks[key]?.input).toBe("問い");
    given.stop();
    expect(given.sink.stopped).toEqual([0]);
  });

  it("やめてすぐ送り直すと、前の返りは新しい待ちに入らない", async () => {
    const given = desk();
    given.send("1回目");
    given.stop();
    given.send("2回目");
    given.sink.reply(0, said("前の答え"));
    await settle();
    expect(given.state().talk.waits[key]).toEqual({ kind: "waiting" });
    given.sink.reply(1, said("後の答え"));
    await settle();
    expect(given.lines()).toEqual(["2回目", "後の答え"]);
  });

  it("口が投げても、返りが拒まれても failed にする", async () => {
    const thrown = desk();
    thrown.send("a", {
      talk: () => {
        throw new Error("x");
      },
    });
    const rejected = desk();
    rejected.send("a");
    rejected.sink.fail(0);
    await settle();
    for (const given of [thrown, rejected]) {
      expect(given.state().talk.waits[key]).toEqual({ kind: "lost", result: "failed", why: null });
      expect(given.flying.size).toBe(0);
    }
  });

  it("知らせる先が投げても、次も送れる", async () => {
    const given = desk();
    const ask = { item, talk: [], draft: { title: "", change: "", criteria: "" } };
    const thrown = (action: ScreenAction): void => {
      if (action.type === "talkReplied") {
        throw new Error("x");
      }
    };
    sayTalk(given.sink, given.flying, thrown, ask);
    given.sink.reply(0, failed);
    await settle();
    expect(given.flying.size).toBe(0);
  });

  it("手順の組は、控えを読んで開き、同じ待ちの表で送って止める", () => {
    const talks = fakeTalkSink();
    const prefs = fakePrefs();
    const session = boardSession({
      source: fakeSource([{ kind: "failed" }]),
      clock: fakeClock(NOW),
      prefs,
      notifier: fakeNotifier(),
      urlHash: fakeLocation(""),
      answers: fakeAnswerSink(),
      changes: fakeChangeSink(),
      steers: fakeSteerSink(),
      talks,
      language: fakeLanguage(),
    });
    const kept = { [key]: { ...EMPTY_TALK, input: "残り" } };
    session.keepTalks(kept);
    expect(session.opening().talk).toEqual({ talks: kept, waits: {} });
    const actions: ScreenAction[] = [];
    const ask = { item, talk: [], draft: { title: "", change: "", criteria: "" } };
    session.talk((a) => actions.push(a), ask);
    session.stopTalk((a) => actions.push(a), key);
    expect(talks.stopped).toEqual([0]);
    expect(actions).toEqual([
      { type: "talkSent", ask },
      { type: "talkStopped", key },
    ]);
  });
});

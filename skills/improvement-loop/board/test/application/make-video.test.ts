import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { type MakeDeps, readMake, sendMake, VOICE_TRIES } from "@/application/use-cases/make-video.use-case";
import { readOrder } from "@/application/use-cases/poll-board.use-case";
import { FreeText } from "@/contract/free-text";
import { parseMake } from "@/contract/loop-board.schema";
import type { MakeReply } from "@/contract/loop-board.types";
import type { MakeAsk } from "@/domain/make";
import type { MakeFetch } from "@/domain/poll-plan";
import type { VideoAsk } from "@/domain/video";
import readyMake from "../fixtures/ready.make.json";
import { NOW } from "../support/boards";
import { fakeChangeSink, fakeClock, fakeSource } from "../support/fakes";

const item = { loop: "k", lane: "a" };
const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
const fetched: MakeFetch = parseMake(readyMake);
const follow: VideoAsk = { act: "chooseMade", item, number: 1, repo: "o/r", replacing: false, id: "m1" };
const stop: MakeAsk = { act: "stop", item, id: "n1", follow };
const sample: MakeAsk = { act: "sample", item, speaker: "3", speed: 1 };
const preparing: MakeReply = {
  kind: "voice",
  result: "preparing",
  why: new FreeText(""),
  voices: { engine: "", voices: [] },
};

function given(reply: (ask: MakeAsk) => Promise<MakeReply> = () => Promise.resolve({ kind: "recorded" })) {
  const source = fakeSource([], undefined, undefined, undefined, undefined, [], fetched);
  const sink = fakeChangeSink("recorded", undefined, reply);
  const clock = fakeClock(NOW);
  const deps: MakeDeps = { sink, source, clock, order: readOrder() };
  let state: ScreenState = initialState();
  const attached: VideoAsk[] = [];
  const dispatch = (action: ScreenAction): void => {
    state = screenReducer(state, action);
  };
  const flights = new Set<string>();
  return {
    deps,
    sink,
    source,
    clock,
    attached,
    dispatch,
    state: () => state,
    send: (ask: MakeAsk) => {
      sendMake(deps, flights, dispatch, ask, (next) => attached.push(next));
    },
  };
}

describe("様子を読む", () => {
  it("読めた様子だけを入れる", async () => {
    const t = given();
    await readMake(t.deps, t.dispatch);
    const kept = t.state().make.data;
    expect(kept?.status).toBe("ready");
    const broken = { ...t.deps, source: { ...t.source, fetchMake: () => Promise.reject(new Error("x")) } };
    await readMake(broken, t.dispatch);
    expect(t.state().make.data).toBe(kept);
  });
});

describe("送る", () => {
  it("作る操作は1つずつ送り、返った後に読み直す", async () => {
    const t = given();
    t.send({ act: "drop", item, id: "m1" });
    t.send({ act: "drop", item, id: "m1" });
    await settle();
    expect(t.sink.makeAsked).toHaveLength(1);
    expect(t.source.made()).toBe(1);
    t.send({ act: "drop", item, id: "m1" });
    await settle();
    expect(t.sink.makeAsked).toHaveLength(2);
  });

  it("作りかけを消せたら続けて付ける窓を開き、断られたら開かない", async () => {
    const done = given();
    done.send(stop);
    await settle();
    expect(done.attached).toEqual([follow]);
    const refused = given(() => Promise.resolve({ kind: "refused", why: "stale" }));
    refused.send(stop);
    await settle();
    expect(refused.attached).toEqual([]);
  });

  it("口が投げたら失敗を知らせる", async () => {
    const t = given(() => Promise.reject(new Error("x")));
    t.send({ act: "continue", item, number: 1, id: "n1" });
    await settle();
    expect(t.state().make.note).toMatchObject({ kind: "lost", result: "failed" });
  });

  it("声が準備中の間は聞き直し、限りで諦める。様子は読み直さない", async () => {
    const t = given(() => Promise.resolve(preparing));
    t.send(sample);
    await settle();
    expect(t.sink.makeAsked).toHaveLength(VOICE_TRIES);
    expect(t.source.made()).toBe(0);
    expect(t.state().make.sample?.state).toBe("preparing");
  });

  it("返事を待つ間に同じ声を選び直すと、送らずにその声に戻す", () => {
    const t = given(() => Promise.resolve(preparing));
    t.send(sample);
    t.send({ ...sample, speaker: "8" });
    t.send(sample);
    expect(t.sink.makeAsked).toHaveLength(2);
    expect(t.state().make.sample?.speaker).toBe("3");
  });

  it("送る手順の中で投げても、次を送れる", async () => {
    const t = given();
    const flights = new Set<string>();
    const boom = (action: ScreenAction): void => {
      if (action.type === "makeReplied") {
        throw new Error("x");
      }
    };
    sendMake(t.deps, flights, boom, stop, () => undefined);
    await settle();
    expect(flights.size).toBe(0);
  });
});

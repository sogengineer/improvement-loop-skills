import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import {
  sendVideo,
  type VideoDeps,
  type VideoFlights,
  watchVideo,
} from "@/application/use-cases/attach-video.use-case";
import { readOrder } from "@/application/use-cases/poll-board.use-case";
import { FreeText } from "@/contract/free-text";
import type { VideoJob, VideoReply } from "@/contract/loop-board.types";
import { openDetail } from "@/domain/open-detail";
import type { VideoFetch } from "@/domain/poll-plan";
import { type VideoAsk, videoKey } from "@/domain/video";
import { NOW, themePullsOf } from "../support/boards";
import { fakeChangeSink, fakeClock, fakeSource } from "../support/fakes";

const item = { loop: "1", lane: "r1/a" };
const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
const job = (working: boolean): VideoJob => ({
  number: 4,
  turn: 1,
  act: "attach",
  working,
  result: working ? "" : "done",
  others: "",
  refused: "",
  said: new FreeText(""),
});
const jobs = (working: boolean): VideoFetch => ({ kind: "ok", jobs: [job(working)] });
const attach: VideoAsk = { act: "attach", item, number: 4, pick: "ab" };

type Given = {
  readonly videos?: readonly VideoFetch[];
  readonly reply?: (ask: VideoAsk) => Promise<VideoReply>;
};

function given({ videos = [], reply = () => Promise.resolve({ kind: "started" }) }: Given = {}) {
  const source = fakeSource(
    [],
    undefined,
    { kind: "failed" },
    { kind: "ok", pulls: themePullsOf() },
    { kind: "failed" },
    videos,
  );
  const sink = fakeChangeSink("recorded", reply);
  const clock = fakeClock(NOW);
  let open = openDetail(item, true);
  const deps: VideoDeps = {
    sink,
    source,
    clock,
    reads: { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() },
    opened: () => open,
  };
  const flights: VideoFlights = { sending: new Set(), watching: new Map() };
  let state: ScreenState = initialState();
  const actions: ScreenAction[] = [];
  const dispatch = (action: ScreenAction): void => {
    actions.push(action);
    state = screenReducer(state, action);
  };
  return {
    deps,
    flights,
    sink,
    source,
    clock,
    actions,
    dispatch,
    state: () => state,
    move: (lane: string | null) => {
      open = lane === null ? null : openDetail({ ...item, lane }, true);
    },
  };
}

const types = (actions: readonly ScreenAction[]): readonly string[] => actions.map((action) => action.type);

describe("様子を読む", () => {
  it("作業が終わるまで1秒ごとに読み、終わったら本文を読み直す", async () => {
    const t = given({ videos: [jobs(true), jobs(true), jobs(false)] });
    await watchVideo(t.deps, t.flights, t.dispatch, item, false);
    expect(t.clock.waits).toEqual([1000, 1000]);
    expect(types(t.actions)).toEqual(["videoHeard", "videoHeard", "videoHeard", "detailed"]);
    expect(t.state().video.jobs[videoKey(item, 4)]?.result).toBe("done");
  });

  it("動いていなければ1回だけ読み、本文は読み直さない", async () => {
    const t = given({ videos: [jobs(false)] });
    await watchVideo(t.deps, t.flights, t.dispatch, item, false);
    expect(types(t.actions)).toEqual(["videoHeard"]);
  });

  it("読めない回が続けば諦める", async () => {
    const t = given();
    await watchVideo(t.deps, t.flights, t.dispatch, item, false);
    expect(t.source.videosFor).toHaveLength(10);
  });

  it("口が投げても、読めなかった回にする", async () => {
    const t = given();
    const deps = { ...t.deps, source: { ...t.source, fetchVideoJobs: () => Promise.reject(new Error("x")) } };
    await watchVideo(deps, t.flights, t.dispatch, item, false);
    expect(t.actions).toHaveLength(10);
  });

  it("別の要求へ移ったら止め、本文も読まない。閉じていれば何も読まない", async () => {
    const t = given({ videos: [jobs(true)] });
    const stopping = { ...t.deps, clock: { ...t.clock, wait: () => Promise.resolve(t.move("other")) } };
    await watchVideo(stopping, t.flights, t.dispatch, item, false);
    expect(types(t.actions)).toEqual(["videoHeard"]);
    t.move(null);
    await watchVideo(t.deps, t.flights, t.dispatch, item, true);
    expect(t.actions).toHaveLength(1);
  });

  it("同じ要求を読み直し始めたら、前の読みは止める", async () => {
    const t = given({ videos: [jobs(true), jobs(false)] });
    await Promise.all([
      watchVideo(t.deps, t.flights, t.dispatch, item, true),
      watchVideo(t.deps, t.flights, t.dispatch, item, true),
    ]);
    expect(types(t.actions).filter((type) => type === "detailed")).toHaveLength(1);
  });

  it("遅れて届いた前の読みは捨てて、出た結果を残す", async () => {
    const t = given();
    const answers: ((fetched: VideoFetch) => void)[] = [];
    const fetchVideoJobs = (): Promise<VideoFetch> => new Promise((resolve) => answers.push(resolve));
    const deps = { ...t.deps, source: { ...t.source, fetchVideoJobs } };
    const older = watchVideo(deps, t.flights, t.dispatch, item, false);
    const newer = watchVideo(deps, t.flights, t.dispatch, item, false);
    answers[1]?.(jobs(false));
    await newer;
    answers[0]?.(jobs(true));
    await older;
    expect(t.state().video.jobs[videoKey(item, 4)]).toMatchObject({ working: false, result: "done" });
  });

  it("本文を聞かない開き方なら、本文は読まない", async () => {
    const t = given({ videos: [jobs(false)] });
    const deps = { ...t.deps, opened: () => openDetail(item, false) };
    await watchVideo(deps, t.flights, t.dispatch, item, true);
    expect(types(t.actions)).toEqual(["videoHeard"]);
  });
});

describe("送る", () => {
  it("送って返りを知らせ、付けるなら様子を読む。同じ操作は送っている間重ねない", async () => {
    const t = given({ videos: [jobs(false)] });
    sendVideo(t.deps, t.flights, t.dispatch, attach);
    sendVideo(t.deps, t.flights, t.dispatch, attach);
    await settle();
    expect(t.sink.videoAsked).toEqual([attach]);
    expect(types(t.actions)).toEqual(["videoAsked", "videoReplied", "videoHeard", "detailed"]);
    sendVideo(t.deps, t.flights, t.dispatch, attach);
    expect(t.sink.videoAsked).toHaveLength(2);
  });

  it("返りを失っても様子は読み、断られたら読まない", async () => {
    const lost = given({ videos: [jobs(false)], reply: () => Promise.reject(new Error("x")) });
    sendVideo(lost.deps, lost.flights, lost.dispatch, { act: "remove", item, number: 4, seen: "s" });
    await settle();
    expect(types(lost.actions)).toContain("videoHeard");
    const refused = given({ reply: () => Promise.resolve({ kind: "refused", why: "busy" }) });
    sendVideo(refused.deps, refused.flights, refused.dispatch, attach);
    await settle();
    expect(types(refused.actions)).toEqual(["videoAsked", "videoReplied"]);
    expect(refused.source.videosFor).toEqual([]);
  });

  it("選ぶ・やめるでは、様子を読まない", async () => {
    const t = given({ reply: () => Promise.resolve({ kind: "canceled" }) });
    sendVideo(t.deps, t.flights, t.dispatch, { act: "choose", item, number: 4, repo: "o/r", replacing: false });
    sendVideo(t.deps, t.flights, t.dispatch, { act: "cancel", item, number: 4, pick: "ab" });
    await settle();
    expect(t.source.videosFor).toEqual([]);
  });

  it("知らせる先が投げても、次の操作は送れる", async () => {
    const t = given({ reply: () => Promise.resolve({ kind: "canceled" }) });
    const thrown = (action: ScreenAction): void => {
      if (action.type === "videoReplied") {
        throw new Error("x");
      }
    };
    sendVideo(t.deps, t.flights, thrown, attach);
    await settle();
    sendVideo(t.deps, t.flights, thrown, attach);
    expect(t.sink.videoAsked).toHaveLength(2);
  });

  it("送った後の様子読みで投げても、外へ漏らさない", async () => {
    const t = given({ videos: [jobs(false)] });
    sendVideo(
      t.deps,
      t.flights,
      (action) => {
        if (action.type === "videoHeard") {
          throw new Error("x");
        }
      },
      attach,
    );
    await settle();
    expect(t.source.videosFor).toHaveLength(1);
  });
});

import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { Theme, VideoJob } from "@/contract/loop-board.types";
import { itemKey } from "@/domain/sending";
import { NO_VIDEO, type VideoBoard, type VideoNote, videoKey } from "@/domain/video";
import { type VideoView, videoView } from "@/domain/views/video.view";
import { loopOf, prWith, themeOf, themePullsWith } from "../support/boards";

const base = loopOf("scene1");
const item = { loop: base.key, lane: "a" };
const theme = (state: Theme["state"], prs = 1): Theme => ({
  ...themeOf(base, "awaiting_merge"),
  state,
  lane: "a",
  prs: Array.from({ length: prs }, (_, i) => prWith({ number: i + 1 })),
});
const pullsOfCount = (count: number, video = "none") =>
  themePullsWith(...Array.from({ length: count }, (_, i) => ({ number: i + 1, video }))).pulls;

type Given = {
  readonly state?: Theme["state"];
  readonly prs?: number;
  readonly app?: boolean | null;
  readonly body?: string;
  readonly board?: Partial<VideoBoard>;
};

const view = ({ state = "awaiting_merge", prs = 1, app = true, body = "none", board = {} }: Given = {}) =>
  videoView({
    item,
    theme: theme(state, prs),
    app,
    pulls: pullsOfCount(prs, body),
    video: { ...NO_VIDEO, ...board },
  });

type Panel = Extract<VideoView, { kind: "panel" }>;
const panel = (given: Given = {}): Panel => {
  const found = view(given);
  if (found?.kind !== "panel") {
    throw new Error("欄が無い");
  }
  return found;
};

const job = (over: Partial<VideoJob>): VideoJob => ({
  number: 1,
  turn: 1,
  act: "attach",
  working: false,
  result: "done",
  others: "",
  refused: "",
  said: new FreeText(""),
  ...over,
});
const key = videoKey(item, 1);
const withJob = (over: Partial<VideoJob>, picks: VideoBoard["picks"] = {}): Given => ({
  board: { jobs: { [key]: job(over) }, picks },
});
const withNote = (note: VideoNote): Given => ({ board: { notes: { [key]: note } } });

describe("解説動画の欄を出すか", () => {
  it("マージ待ちとマージ済みの、PR のある要求にだけ出し、2つ以上のときだけ選ぶ部品を持つ", () => {
    for (const state of ["awaiting_merge", "merged"] as const) {
      expect(panel({ state }).choices).toEqual([]);
      expect(panel({ state, prs: 2 }).choices).toEqual([1, 2]);
    }
    for (const state of ["abandoned", "asking"] as const) {
      expect(view({ state })).toBeNull();
      expect(view({ state, app: false })).toBeNull();
    }
    expect(view({ prs: 0 })).toBeNull();
    expect(view({ prs: 0, app: false })).toBeNull();
  });

  it("ブラウザ版は1文の案内だけで、まだ分からないうちは出さない", () => {
    expect(view({ app: false })).toEqual({ kind: "appOnly" });
    expect(view({ app: null })).toBeNull();
  });

  it("選んだ番号の PR を出す。GitHub の中身が無ければ出さない", () => {
    expect(panel({ prs: 2 }).number).toBe(1);
    expect(panel({ prs: 2, board: { selected: { [itemKey(item)]: 2 } } }).number).toBe(2);
    expect(videoView({ item, theme: theme("merged"), app: true, pulls: [], video: NO_VIDEO })).toBeNull();
  });
});

describe("本文ごとの字とボタン", () => {
  it("付いていない・付いている・途中・壊れている", () => {
    expect(panel()).toMatchObject({ attach: "attach", remove: false, openPull: false });
    expect(panel({ body: "attached" })).toMatchObject({ body: "attached", attach: "replace", remove: true });
    expect(panel({ body: "partial" })).toMatchObject({ attach: "attach", remove: true });
    expect(panel({ body: "broken" })).toMatchObject({ attach: null, remove: false, openPull: true });
  });
});

describe("今の様子", () => {
  it("送った直後の覚えは、配る側の様子より先に出す", () => {
    expect(panel(withNote({ kind: "choosing" }))).toMatchObject({ busy: true, status: { kind: "choosing" } });
    expect(panel(withNote({ kind: "sending", act: "remove" }))).toMatchObject({
      busy: true,
      status: { kind: "working", act: "remove" },
    });
    expect(panel(withNote({ kind: "refused", why: "oldGh" }))).toMatchObject({
      busy: false,
      status: { kind: "refused", why: "oldGh" },
    });
  });

  it("作業中はボタンを止める", () => {
    expect(panel(withJob({ working: true, result: "" }))).toMatchObject({
      busy: true,
      status: { kind: "working", act: "attach" },
      retry: null,
    });
    expect(panel(withJob({ result: "" })).status).toBeNull();
  });

  it("付いた・別の直しあり・確かめられない・途中では、PR を開けるようにする", () => {
    expect(panel(withJob({})).openPull).toBe(false);
    for (const over of [{ others: "edited" }, { others: "unchecked" }, { result: "partial" }] as const) {
      expect(panel(withJob(over)).openPull).toBe(true);
    }
  });

  it("分からないか変わらなかったときは、同じ写しでもう一度送れる。断られた時は出さない", () => {
    const picks = { [key]: "ab" };
    for (const result of ["unknown", "unchanged"] as const) {
      expect(panel(withJob({ result }, picks)).retry).toEqual({ act: "attach", item, number: 1, pick: "ab" });
      expect(panel(withJob({ result })).retry).toBeNull();
      expect(panel(withJob({ result, act: "remove" })).retry).toBeNull();
      const marked = { board: { jobs: { [key]: job({ result, act: "remove" }) }, marks: { [key]: "s" } } };
      expect(panel(marked).retry).toEqual({ act: "remove", item, number: 1, seen: "s" });
    }
    expect(panel(withJob({ result: "unchanged", refused: "busy" }, picks))).toMatchObject({
      retry: null,
      status: { why: "busy" },
    });
    expect(panel(withJob({}, picks)).retry).toBeNull();
  });
});

import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import { parseMake } from "@/contract/loop-board.schema";
import type { Make, MakeReply } from "@/contract/loop-board.types";
import { attachPlan, type MakeAsk, makeLeft, makeReduced, NO_MAKE, voicesOf } from "@/domain/make";
import { AUTO, wireOrder } from "@/domain/make-order";
import { NO_VIDEO, type VideoAsk, type VideoBoard, videoKey, videoReduced } from "@/domain/video";
import readyMake from "../fixtures/ready.make.json";

const item = { loop: "k", lane: "a" };
const data = ((): Make => {
  const read = parseMake(readyMake);
  if (read.kind !== "ok") {
    throw new Error(read.kind);
  }
  return read.make;
})();
const ask: MakeAsk = { act: "ask", item, number: 1, order: wireOrder(AUTO) };
const sample: MakeAsk = { act: "sample", item, speaker: "3", speed: 1.1 };
const send = (given: MakeAsk, reply: MakeReply, from = NO_MAKE) =>
  makeReduced(makeReduced(from, { type: "makeAsked", ask: given }), { type: "makeReplied", ask: given, reply });

describe("解説動画を作る状態", () => {
  it("送る間は押せず、始まったら窓と直した欄を忘れる", () => {
    const dialog = { kind: "order", item, number: 1 } as const;
    let make = makeReduced(NO_MAKE, { type: "makeDialog", dialog });
    make = makeReduced(make, { type: "makeEdited", item, number: 1, edits: { who: "a" } });
    make = makeReduced(make, { type: "makeEdited", item, number: 1, edits: { title: null } });
    expect(make.edits[videoKey(item, 1)]).toEqual({ who: "a", title: null });
    expect(makeReduced(make, { type: "makeAsked", ask }).sending).toBe(true);
    expect(send(ask, { kind: "started" }, make)).toMatchObject({ sending: false, dialog: null, edits: {} });
    expect(send({ act: "drop", item, id: "m1" }, { kind: "recorded" }, make)).toMatchObject({
      dialog: null,
      note: null,
    });
    expect(makeLeft(make).dialog).toBeNull();
  });

  it("足りない物は直した欄と窓を残し、断りと届かない返りは知らせる", () => {
    const dialog = { kind: "order", item, number: 1 } as const;
    const open = makeReduced(NO_MAKE, { type: "makeDialog", dialog });
    const needs = send(ask, { kind: "notReady", needs: [{ name: "ffmpeg", fix: "f" }], faults: [] }, open);
    expect(needs).toMatchObject({ dialog, note: { kind: "needs" } });
    expect(send(ask, { kind: "refused", why: "busy" }, open).note).toMatchObject({ why: "busy" });
    expect(send({ act: "stop", item, id: "n" }, { kind: "lost", result: "failed" }).note).toEqual({
      key: videoKey(item, 0),
      kind: "lost",
      result: "failed",
    });
  });

  it("断られた欄を直すとその欄の断りだけが消え、ほかの PR を直しても残る", () => {
    const faults = ["audience.who", "title", "order_id"].map((field) => ({ field, message: new FreeText("m") }));
    const needs = send(ask, { kind: "notReady", needs: [], faults });
    const left = (number: number) =>
      makeReduced(needs, { type: "makeEdited", item, number, edits: { who: "a" } }).refused?.faults.map(
        (fault) => fault.field,
      );
    expect(left(1)).toEqual(["title", "order_id"]);
    expect(left(2)).toEqual(["audience.who", "title", "order_id"]);
  });

  it("声のサンプルは準備中・できた・作れない理由を持ち、ほかの操作を止めない", () => {
    const heard = makeReduced(NO_MAKE, { type: "makeHeard", make: data });
    const voices = { engine: "E", voices: [] };
    const asked = makeReduced(heard, { type: "makeAsked", ask: sample });
    expect([asked.sending, asked.sample?.state]).toEqual([false, "preparing"]);
    const why = new FreeText("理由");
    const failed = send(sample, { kind: "voice", result: "failed", why, voices }, heard);
    expect([failed.sample?.why, voicesOf(failed)]).toEqual([why, []]);
    expect(send(sample, { kind: "voice", result: "ready", why, voices }).sample).toMatchObject({
      state: "ready",
      why: null,
    });
    expect(send({ act: "voices", item }, { kind: "voice", result: "ready", why, voices }).sample).toBeNull();
    expect(send(sample, { kind: "lost", result: "failed" }).sample?.state).toBe("failed");
    expect(send({ act: "voices", item }, { kind: "lost", result: "failed" }).sample?.state).toBe("failed");
    expect(voicesOf(NO_MAKE)).toEqual([]);
  });

  it("一覧が空のままなら、準備中を出し、作れない理由を残す", () => {
    const voices = { engine: "", voices: [] };
    const list: MakeAsk = { act: "voices", item };
    expect(makeReduced(NO_MAKE, { type: "makeAsked", ask: list }).sample?.state).toBe("preparing");
    const why = new FreeText("起こせない");
    expect(send(list, { kind: "voice", result: "failed", why, voices }).sample).toMatchObject({ state: "failed", why });
    const heard = makeReduced(NO_MAKE, { type: "makeHeard", make: data });
    expect(makeReduced(heard, { type: "makeAsked", ask: list }).sample).toBeNull();
  });

  it("後から選んだ声があれば、前の声の返事はサンプルに入れない", () => {
    const later: MakeAsk = { act: "sample", item, speaker: "8", speed: 1.1 };
    const ready: MakeReply = { kind: "voice", result: "ready", why: new FreeText(""), voices: data.voices };
    let make = makeReduced(NO_MAKE, { type: "makeAsked", ask: sample });
    make = makeReduced(make, { type: "makeAsked", ask: later });
    make = makeReduced(make, { type: "makeReplied", ask: later, reply: ready });
    make = makeReduced(make, { type: "makeReplied", ask: sample, reply: ready });
    expect(make.sample).toMatchObject({ speaker: "8", state: "ready" });
    make = makeReduced(make, { type: "makeReplied", ask: sample, reply: { kind: "lost", result: "failed" } });
    expect(make.sample?.state).toBe("ready");
  });
});

describe("付ける操作", () => {
  it("作り直す間は出さず、止まったときは作りかけを消す確かめを挟む", () => {
    expect(attachPlan("ready")).toBe("direct");
    expect(attachPlan("remakeStopped")).toBe("confirmStop");
    for (const status of ["idle", "working", "stopped", "remaking"] as const) {
      expect(attachPlan(status)).toBeNull();
    }
  });

  const review = (id: string): VideoAsk => ({ act: "chooseMade", item, number: 1, repo: "o/r", replacing: false, id });
  const shown = (video: VideoBoard, id: string): VideoBoard =>
    videoReduced(videoReduced(video, { type: "videoAsked", ask: review(id) }), {
      type: "videoReplied",
      ask: review(id),
      reply: { kind: "review", review: { pick: `p${id}`, name: new FreeText("v"), size: 1, public: true } },
    });
  const watched = (video: VideoBoard) => (video.dialog?.kind === "review" ? video.dialog.watched : null);

  it("見終えたことは動画の番号ごとに残り、番号が替わると消える", () => {
    const first = shown(NO_VIDEO, "m1");
    expect(watched(first)).toBe(false);
    const seen = videoReduced(first, { type: "videoPlayed", ranges: [[0, 10]], duration: 10 });
    const closed = videoReduced(seen, { type: "videoClosed" });
    expect(watched(shown(closed, "m1"))).toBe(true);
    expect(watched(shown(closed, "m2"))).toBe(false);
  });
});

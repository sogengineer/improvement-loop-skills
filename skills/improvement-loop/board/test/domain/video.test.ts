import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { VideoJob, VideoReply } from "@/contract/loop-board.types";
import {
  canAttach,
  NO_VIDEO,
  selectedPull,
  type VideoAction,
  type VideoAsk,
  type VideoBoard,
  type VideoDialogState,
  videoKey,
  videoReduced,
  watchedAll,
} from "@/domain/video";

const item = { loop: "1", lane: "r1/a" };
const key = videoKey(item, 4);
const choose: VideoAsk = { act: "choose", item, number: 4, repo: "o/r", replacing: false };
const attach: VideoAsk = { act: "attach", item, number: 4, pick: "ab" };
const remove: VideoAsk = { act: "remove", item, number: 4, seen: "s" };
const review = (open: boolean): VideoReply => ({
  kind: "review",
  review: { pick: "ab", name: new FreeText("a.mp4"), size: 3, public: open },
});
const job = (over: Partial<VideoJob> = {}): VideoJob => ({
  number: 4,
  turn: 1,
  act: "attach",
  working: false,
  result: "done",
  others: "",
  refused: "",
  said: new FreeText(""),
  ...over,
});
const run = (...actions: readonly VideoAction[]): VideoBoard => actions.reduce(videoReduced, NO_VIDEO);
const asked = (ask: VideoAsk): VideoAction => ({ type: "videoAsked", ask });
const replied = (ask: VideoAsk, reply: VideoReply): VideoAction => ({ type: "videoReplied", ask, reply });
const heard = (...jobs: readonly VideoJob[]): VideoAction => ({
  type: "videoHeard",
  item,
  fetched: { kind: "ok", jobs: [...jobs] },
});
const opened = (open = true): readonly VideoAction[] => [asked(choose), replied(choose, review(open))];
const dialogOf = (video: VideoBoard): Extract<VideoDialogState, { kind: "review" }> => {
  if (video.dialog?.kind !== "review") {
    throw new Error("見直しの窓が無い");
  }
  return video.dialog;
};
const played = (...ranges: (readonly [number, number])[]): VideoAction => ({
  type: "videoPlayed",
  ranges,
  duration: 10,
});

describe("最後まで見たか", () => {
  it("通して再生すれば見た。端の丸めは許す", () => {
    expect(watchedAll([[0, 10]], 10)).toBe(true);
    expect(watchedAll([[0.1, 9.9]], 10)).toBe(true);
    expect(
      watchedAll(
        [
          [5, 10],
          [0, 5],
        ],
        10,
      ),
    ).toBe(true);
    expect(watchedAll([[0, 11]], 10)).toBe(true);
  });

  it("先へ飛ばして終わりまで来ても、見たことにしない", () => {
    expect(
      watchedAll(
        [
          [0, 2],
          [8, 10],
        ],
        10,
      ),
    ).toBe(false);
    expect(
      watchedAll(
        [
          [0, 6],
          [2, 6],
        ],
        10,
      ),
    ).toBe(false);
    expect(watchedAll([], 10)).toBe(false);
  });

  it("途中の短い飛ばしや、何も再生していない短い動画は、見たことにしない", () => {
    expect(
      watchedAll(
        [
          [0, 0.1],
          [0.3, 10],
        ],
        10,
      ),
    ).toBe(false);
    expect(watchedAll([], 0.2)).toBe(false);
  });

  it("長さが分からないうちは、見たことにしない", () => {
    for (const duration of [0, Number.NaN, Number.POSITIVE_INFINITY]) {
      expect(watchedAll([[0, 10]], duration)).toBe(false);
    }
  });

  it("1秒より長く抜けていれば、どんな区切り方でも見ていない", () => {
    fc.assert(
      fc.property(fc.double({ min: 0, max: 8, noNaN: true }), (from) => {
        expect(
          watchedAll(
            [
              [0, from],
              [from + 1.5, 10],
            ],
            10,
          ),
        ).toBe(false);
      }),
    );
  });
});

describe("見直し", () => {
  it("だれでも見られる動画は、通して再生するまで付けられない。非公開は見なくてもよい", () => {
    const open = run(...opened());
    expect(canAttach(dialogOf(open))).toBe(false);
    expect(canAttach(dialogOf(videoReduced(open, played([0, 2], [8, 10]))))).toBe(false);
    expect(canAttach(dialogOf(videoReduced(open, played([0, 10]))))).toBe(true);
    expect(canAttach(dialogOf(run(...opened(false))))).toBe(true);
  });

  it("選び直すと、見直しからになる", () => {
    const watched = run(...opened(), played([0, 10]));
    const again = [asked(choose), replied(choose, review(true))].reduce(videoReduced, watched);
    expect(dialogOf(again).watched).toBe(false);
  });

  it("再生の知らせは、変わらなければ同じ状態を返す", () => {
    const open = run(...opened());
    expect(videoReduced(open, played([0, 2]))).toBe(open);
    const watched = videoReduced(open, played([0, 10]));
    expect(videoReduced(watched, played([0, 10]))).toBe(watched);
    expect(videoReduced(NO_VIDEO, played([0, 10]))).toBe(NO_VIDEO);
  });

  it("再生できない形式は覚える。窓が無ければ何もしない", () => {
    expect(dialogOf(run(...opened(), { type: "videoUnplayable" })).unplayable).toBe(true);
    expect(run({ type: "videoUnplayable" })).toBe(NO_VIDEO);
  });

  it("窓を閉じる", () => {
    expect(run(...opened(), { type: "videoClosed" }).dialog).toBeNull();
    const asked = run({ type: "videoRemoveAsked", item, number: 4, seen: "s" });
    expect(asked.dialog).toEqual({ kind: "remove", item, number: 4, seen: "s" });
  });

  it("選ぶ窓をやめたら覚えを消し、選び直しの断りは窓にも出す", () => {
    const first = run(asked(choose));
    expect(first.notes[key]).toEqual({ kind: "choosing" });
    expect(videoReduced(first, replied(choose, { kind: "canceled" })).notes).toEqual({});
    const again = run(...opened(), asked(choose));
    expect(dialogOf(again).note).toEqual({ kind: "choosing" });
    const refused = videoReduced(again, replied(choose, { kind: "refused", why: "notMp4" }));
    expect(dialogOf(refused).note).toEqual({ kind: "refused", why: "notMp4" });
    expect(refused.notes[key]).toEqual({ kind: "refused", why: "notMp4" });
  });

  it("ほかの PR の窓の覚えは替えない", () => {
    const other: VideoAsk = { ...choose, number: 5 };
    const both = run(...opened(), asked(other));
    expect(dialogOf(both).note).toBeNull();
  });

  it("選んだ返りは、選んだ問いにだけ効く", () => {
    expect(run(asked(attach), replied(attach, review(true))).dialog).toBeNull();
  });
});

describe("送った後", () => {
  it("付けると窓を閉じ、写しを覚え、前の結果を捨てる", () => {
    const sent = run(heard(job()), ...opened(), asked(attach));
    expect(sent).toMatchObject({ dialog: null, picks: { [key]: "ab" }, jobs: {} });
    expect(sent.notes[key]).toEqual({ kind: "sending", act: "attach" });
    expect(run(asked(remove)).picks).toEqual({});
  });

  it("受け付けた返りと取り消しは、何も替えない。取り消しは覚えも残さない", () => {
    const sent = run(asked(attach));
    expect(videoReduced(sent, replied(attach, { kind: "started" }))).toBe(sent);
    expect(videoReduced(sent, replied(attach, { kind: "recorded" }))).toBe(sent);
    const cancel: VideoAsk = { act: "cancel", item, number: 4, pick: "ab" };
    expect(videoReduced(sent, asked(cancel))).toBe(sent);
    expect(videoReduced(sent, replied(cancel, { kind: "recorded" }))).toBe(sent);
  });

  it("届いた様子は、送った覚えを消して要求の PR ごとに持つ", () => {
    const done = run(asked(attach), heard(job({ working: true, result: "" })));
    expect(done.notes).toEqual({});
    expect(done.jobs[key]?.working).toBe(true);
  });

  it("返りを失った覚えは、送る前の仕事の様子では消えず、動いていると分かれば消える", () => {
    const lost = run(heard(job()), asked(attach), replied(attach, { kind: "lost", result: "unreachable" }));
    expect(videoReduced(lost, heard(job())).notes[key]).toEqual({ kind: "lost", result: "unreachable" });
    expect(videoReduced(lost, heard(job({ working: true, result: "" }))).notes).toEqual({});
  });

  it("返りを失っても、今回の仕事が終わったと読めれば結果を出す", () => {
    const lost = run(heard(job()), asked(attach), replied(attach, { kind: "lost", result: "unreachable" }));
    const done = videoReduced(lost, heard(job({ turn: 2, others: "edited" })));
    expect(done.notes).toEqual({});
    expect(done.jobs[key]?.others).toBe("edited");
  });

  it("読めない様子は何も替えない", () => {
    const sent = run(asked(attach));
    expect(videoReduced(sent, { type: "videoHeard", item, fetched: { kind: "failed" } })).toBe(sent);
  });
});

describe("どの PR か", () => {
  it("選んだ番号が無ければ、1つ目にする", () => {
    const chosen = run({ type: "videoSelected", item, number: 5 });
    expect(selectedPull(chosen, item, [4, 5])).toBe(5);
    expect(selectedPull(chosen, item, [4])).toBe(4);
    expect(selectedPull(NO_VIDEO, item, [])).toBeNull();
  });
});

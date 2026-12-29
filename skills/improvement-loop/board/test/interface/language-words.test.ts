import { describe, expect, it } from "vitest";
import { momentOf } from "@/domain/durations";
import { copyOf } from "@/interface/copy/ui-copy";
import { loopOf, themeOf } from "../support/boards";

const ja = copyOf("ja");
const en = copyOf("en");
const NOW = Date.parse("2026-12-30T03:00:00Z");
const at = (iso: string) => momentOf(Date.parse(iso), NOW, 540);

describe("数の字は、英語では1と2で形が替わる", () => {
  it.each([
    ["attentionText", [en.attentionText(1), en.attentionText(2)], ["Your turn: 1", "Your turn: 2"]],
    ["timesText", [en.timesText(1), en.timesText(2)], ["1 time", "2 times"]],
    ["changesText", [en.changesText(1), en.changesText(2)], ["1 file", "2 files"]],
    ["pullsName", [en.pullsName([7]), en.pullsName([7, 8])], ["PR #7", "2 PRs"]],
    [
      "mergePickedText",
      [en.mergePickedText(1), en.mergePickedText(2)],
      ["Merge 1 selected request", "Merge 2 selected requests"],
    ],
  ])("%s", (_name, got, want) => {
    expect(got).toEqual(want);
  });

  it("durationText は分と時間の単位を数で替えない", () => {
    const spans = (["minutes", "hours"] as const).flatMap((unit) => [1, 2].map((count) => ({ unit, count })));
    expect(spans.map(en.durationText)).toEqual(["1 min", "2 min", "1 hr", "2 hr"]);
  });
});

describe("まとめてマージの英語の字", () => {
  const prs = [7, 8].map((number) => ({ repo: "app", number }));

  it("PR が2本ある要求の説明は、途中で止まれば先にマージした分が残ると読める", () => {
    const note = en.mergeAskNote({
      key: "k",
      target: { item: { loop: "l", lane: "r1/t" }, pulls: [] },
      title: themeOf(loopOf("scene2"), "asking").title,
      prs,
      unapproved: false,
      unchecked: false,
      intoMain: true,
    });
    expect(note).toContain("merged ones stay");
    expect(note).not.toContain("none are merged");
  });

  it("要求1件の確認の見出しは、PR が1本なら単数、2本なら複数になる", () => {
    const row = {
      key: "k",
      target: { item: { loop: "l", lane: "r1/t" }, pulls: [] },
      title: themeOf(loopOf("scene2"), "asking").title,
      unapproved: false,
      unchecked: false,
      intoMain: true,
    };
    const titles = [prs.slice(0, 1), prs].map((some) => en.mergeAskTitle([{ ...row, prs: some }]));
    expect(titles).toEqual([
      expect.stringMatching(/^Merge PR [^+]*\?$/),
      expect.stringMatching(/^Merge PRs .*\+.*\?$/),
    ]);
  });

  it("要求の件数は、PR の本数でなく要求の数として読める", () => {
    const notes = [1, 2].flatMap((total) => [
      en.mergeNoteText({ kind: "confirming", id: 1, total }),
      en.mergeNoteText({ kind: "merging", id: 1, at: 1, total }),
      en.mergeNoteText({ kind: "done", id: 1, merged: total, left: [] }),
    ]);
    expect(notes).toEqual([
      "Waiting for you to confirm your identity. Then 1 request merges in order.",
      "Merging request 1 of 1.",
      "Merged 1 request.",
      "Waiting for you to confirm your identity. Then 2 requests merge in order.",
      "Merging request 1 of 2.",
      "Merged 2 requests.",
    ]);
  });
});

describe("日付とトークン", () => {
  it("同じ入力から、日本語は今と同じ字、英語は月の名の字になる", () => {
    const moments = ["2026-12-27T00:12:00Z", "2025-12-31T00:12:00Z"].map(at);
    expect(moments.map(ja.momentText)).toEqual(["12/27\u00a009:12", "2025/12/31\u00a009:12"]);
    expect(moments.map(en.momentText)).toEqual(["Dec 27\u00a009:12", "Dec 31, 2025\u00a009:12"]);
    const started = { kind: "started", day: { year: 2026, month: 12, day: 27 }, clock: "09:12" } as const;
    expect(ja.loopTitleText(started)).toBe("12/27 09:12 に始めたループ");
    expect(en.loopTitleText(started)).toBe("Loop from Dec 27, 09:12");
    expect(ja.queuedAtText(started)).toBe("12/27 09:12 に追加");
    expect(en.queuedAtText(started)).toBe("Added Dec 27, 09:12");
  });

  it.each([
    [450_000, "45万", "450K"],
    [999_499, "100万", "999K"],
    [999_500, "100万", "1.0M"],
    [2_300_000, "230万", "2.3M"],
  ])("%d トークンは %s と %s", (tokens, japanese, english) => {
    const model = { model: "m", tokens, share: 100 };
    expect([ja.tokenText(model), en.tokenText(model)]).toEqual([japanese, english]);
  });
});

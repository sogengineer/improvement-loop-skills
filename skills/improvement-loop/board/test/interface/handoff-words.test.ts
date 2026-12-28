import { describe, expect, it } from "vitest";
import type { Handoff } from "@/contract/loop-board.types";
import type { Station } from "@/domain/views/drawer.view";
import type { DidView } from "@/domain/views/handoff.view";
import {
  againTexts,
  backText,
  changesText,
  didText,
  fromText,
  groupName,
  receivedName,
  stationSay,
  toText,
  whoText,
} from "@/interface/copy/ui-labels";

const did = (over: Partial<DidView>): DidView => ({
  step: "design",
  phase: "done",
  end: "pass",
  count: null,
  commits: [],
  again: [],
  ...over,
});

describe("受け渡しの言葉", () => {
  it.each([
    ["design", null, "受け入れの条件とスライスに分けました。"],
    ["design", 2, "要求の前提を2件確かめ、受け入れの条件とスライスに分けました。"],
    ["implement", 0, "コードは変えていません。"],
    ["implement", 3, "コミットを3件足しました。"],
    ["check", 0, "検査を回しました。"],
    ["check", 4, "検査を4個回しました。"],
    ["review", 1, "実装とは別のエージェントが、変更を読みました。"],
    ["accept", null, "受け入れの条件を、動かして確かめました。"],
    ["accept", 2, "受け入れの条件を2件、動かして確かめました。"],
    ["publish", null, "PR を作りました。"],
  ] as const)("終わった %s（数は %s）は「%s」", (step, count, words) => {
    expect(didText(did({ step, count }))).toBe(words);
  });

  it.each([
    ["design", "前提を確かめ、設計を書いています。"],
    ["implement", "実装しています。"],
    ["check", "検査を回しています。"],
    ["review", "変更を読んでいます。"],
    ["accept", "動かして確かめています。"],
    ["publish", "PR を作っています。"],
  ] as const)("進めている %s は「%s」", (step, words) => {
    expect(didText(did({ step, phase: "running", end: null }))).toBe(words);
  });

  it("問い・打ち切り・公開の前で戻したときは、数より終わり方を言う", () => {
    expect(didText(did({ end: "ask", count: 3 }))).toBe("途中で、あなたに聞くことが出ました。");
    expect(didText(did({ end: "abandon" }))).toBe("前提が外れたので、ここで打ち切りました。");
    expect(didText(did({ step: "publish", end: "back" }))).toBe("PR を出す前に止めました。");
    expect(didText(did({ phase: "idle", end: null }))).toBe("まだ始まっていません。");
    expect(didText(did({ phase: "stopped", end: null }))).toBe("途中で止まっています。");
  });

  it.each([
    [null, "要件の誤り"],
    [{ kind: "findings", count: 2 }, "重大な指摘 2件"],
    [{ kind: "criteria", count: 1 }, "条件が1件 足りない"],
    [{ kind: "check", count: 0 }, "検査に落ちた"],
    [{ kind: "ci", count: 0 }, "CI に落ちた"],
    [{ kind: "precheck", count: 0 }, "PR の前の検査に落ちた"],
    [{ kind: "conflict", count: 0 }, "main とコンフリクト"],
    [{ kind: "publish", count: 0 }, "公開できなかった"],
  ] satisfies readonly (readonly [Handoff["back"], string])[])("戻した理由 %o は「%s」", (back, words) => {
    expect(backText(back)).toBe(words);
  });

  it("やり直しの知らない理由は、同じ文にまとめて回数を足す", () => {
    const again = [
      { why: "usage_limit", count: 1 },
      { why: "mystery", count: 2 },
      { why: "another", count: 3 },
    ];
    expect(againTexts(again)).toEqual(["使用量の上限で、1回やり直しました。", "返答を受け取れず、5回やり直しました。"]);
  });

  it("したエージェント・相手・変更の数の言葉", () => {
    const note = { kind: "took", minutes: 4 } as const;
    const who = (kind: Handoff["who"]["kind"], models: string[]) =>
      whoText({ who: { kind, models }, note, did: did({}) });
    expect(who("agent", ["Opus"])).toBe("設計のエージェント・Opus・4分");
    expect(who("independent", [])).toBe("独立レビュー・4分");
    expect(who("machine", [])).toBe("機械の検査・4分");
    expect(who("engine", [])).toBe("エンジン・4分");
    expect(fromText({ kind: "you" })).toBeNull();
    expect(fromText({ kind: "intake" })).toBe("受け付け から");
    expect(toText({ kind: "you" })).toBe("あなた へ");
    expect(changesText(0)).toBe("変えたファイルはありません");
    expect([receivedName("changes"), groupName("changes"), receivedName("criteria")]).toEqual([
      "ここまでの変更",
      "変更",
      "受け入れの条件",
    ]);
  });

  it("駅の読み上げの名前に、回・状態・時間・戻した理由が入る", () => {
    const station: Station = {
      id: "s",
      name: "実装",
      lap: 2,
      state: "done",
      note: { kind: "took", minutes: 6 },
      mark: null,
      href: "#",
      selected: false,
      back: null,
    };
    expect(stationSay(station, "検査に落ちた")).toBe("実装 2回目 済み 6分、戻した理由: 検査に落ちた");
    expect(stationSay({ ...station, lap: 1 }, null)).toBe("実装 済み 6分");
  });
});

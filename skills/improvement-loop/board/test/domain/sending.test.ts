import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  ANSWER_LIMIT,
  drafted,
  draftKey,
  flightKey,
  forgotten,
  haltKey,
  isHaltKey,
  itemKey,
  NOTHING_SENT,
  outdated,
  replied,
  type SendRequest,
  sendKey,
  sent,
  turnKey,
  unrecorded,
  withAccepted,
} from "@/domain/sending";
import { boardOf, boardWith, loopOf, loopWith, themeOf, unreadableOf } from "../support/boards";

const answer: SendRequest = { kind: "answer", lane: "r1/a", at: 1, question: "q1", choice: "x", text: "t" };
const halt: SendRequest = { kind: "instruct", instruction: "halt", lane: "" };
const restart: SendRequest = { kind: "restart" };
const key = draftKey("1", "r1/a", "q1", 1);
const written = drafted(NOTHING_SENT, key, { choice: "x", text: "t" });

describe("送る様子と書きかけの答え", () => {
  it("操作・宛先・ループごとに鍵が分かれる", () => {
    const keys = [
      sendKey("1", answer),
      sendKey("1", halt),
      sendKey("1", restart),
      sendKey("2", restart),
      sendKey("1", { kind: "instruct", instruction: "retry", lane: "r1/a", at: 1 }),
      sendKey("1", { kind: "instruct", instruction: "abandon", lane: "r1/a", at: 1 }),
    ];
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("送っている間は sending、記録できたら様子と下書きを消す", () => {
    const sending = sent(written, "1", answer);
    expect(sending.sends[sendKey("1", answer)]).toEqual({ kind: "sending" });
    const done = replied(sending, "1", answer, "recorded");
    expect(done).toEqual(NOTHING_SENT);
  });

  it("送れなければ理由を残し、選んだ案と字はそのまま", () => {
    for (const result of ["gone", "busy", "not_started", "failed", "refused"] as const) {
      const state = replied(sent(written, "1", answer), "1", answer, result);
      expect(state.sends[sendKey("1", answer)]).toEqual({ kind: "failed", result, at: 1 });
      expect(state.drafts[key]).toEqual({ choice: "x", text: "t" });
    }
  });

  it("答えでない操作が記録できても、下書きは残る", () => {
    expect(replied(sent(written, "1", halt), "1", halt, "recorded")).toEqual(written);
  });

  it("問いが起きた時刻まで同じでなければ、下書きは引き継がない", () => {
    expect(draftKey("1", "r1/a", "q1", 2)).not.toBe(key);
  });

  it("受け付けられた番は覚え、番が記録から消えたら忘れる", () => {
    const done = replied(sent(written, "1", answer), "1", answer, "recorded", "r1/a");
    expect(done.accepted).toEqual({ [turnKey("1", "r1/a", 1)]: { item: "r1/a", kind: "answer" } });
    expect(forgotten(done, null, null).accepted).toEqual({});
    expect(forgotten(done, boardWith(unreadableOf("1")), null).accepted).toEqual({});
    expect(replied(sent(written, "1", halt), "1", halt, "recorded", "r1/a").accepted).toEqual({});
    expect(replied(sent(written, "1", restart), "1", restart, "recorded", "r1/a").accepted).toEqual({});
  });

  it("「もう番が終わっている」は、引き出しを移ったら忘れる", () => {
    const gone = replied(sent(written, "1", answer), "1", answer, "gone", "r1/a");
    const failed = replied(sent(gone, "1", halt), "1", halt, "failed");
    expect(Object.keys(forgotten(failed, null, "r1/a").sends)).toEqual([sendKey("1", halt)]);
    const nowhere = replied(sent(NOTHING_SENT, "1", restart), "1", restart, "gone");
    expect(forgotten(nowhere, null, "r1/a").sends).toEqual({});
  });

  it("「記録していない」は、送った引き出しにだけ出し、次に送ると消える", () => {
    const gone = replied(sent(written, "1", answer), "1", answer, "gone", "r1/a");
    expect(unrecorded(gone, "1", "r1/a")).toBe("answer");
    expect(unrecorded(gone, "1", "r1/b")).toBeNull();
    expect(unrecorded(gone, "2", "r1/a")).toBeNull();
    const retry: SendRequest = { kind: "instruct", instruction: "retry", lane: "r1/a", at: 2 };
    expect(unrecorded(sent(gone, "1", retry), "1", "r1/a")).toBeNull();
    const lost = replied(sent(NOTHING_SENT, "1", retry), "1", retry, "gone", "r1/a");
    expect(unrecorded(lost, "1", "r1/a")).toBe("instruct");
  });

  it("同じレーンの答え・もう一度・やめるは1つずつ、止めると再開は別", () => {
    const abandon: SendRequest = { kind: "instruct", instruction: "abandon", lane: "r1/a", at: 1 };
    expect(flightKey("1", abandon)).toBe(flightKey("1", answer));
    expect(flightKey("1", halt)).not.toBe(flightKey("1", restart));
  });

  it("受け付けた番は画面から外し、待っていたテーマは「受け付けた」にする", () => {
    const loop = loopOf("scene2");
    const theme = themeOf(loop, "asking");
    const [turn] = theme.turns;
    const board = boardWith(loop);
    const accepted = { [turnKey(loop.key, turn?.lane ?? "", turn?.at ?? 0)]: { item: "x", kind: "answer" as const } };
    const [shown] = withAccepted(board, accepted).loops;
    expect(shown?.kind === "read" ? shown.themes.find((t) => t.lane === theme.lane) : null).toMatchObject({
      state: "received",
      turns: [],
    });
    expect(shown).toMatchObject({ turns: loop.turns - 1 });
    expect(withAccepted(board, {})).toBe(board);
    const running = loopWith(loop, { themes: loop.themes.map((t) => ({ ...t, state: "running" as const })) });
    const [still] = withAccepted(boardWith(running), accepted).loops;
    expect(still?.kind === "read" ? still.themes.map((t) => t.state) : []).not.toContain("received");
  });

  it("受け付けた番が合えば画面の番も残さず、記録にある間は覚える", () => {
    const loop = loopOf("scene2");
    const [turn] = themeOf(loop, "asking").turns;
    const lane = turn?.lane ?? "";
    const request: SendRequest = { kind: "answer", lane, at: turn?.at ?? 0, question: "q1", choice: "x", text: "" };
    const done = replied(sent(NOTHING_SENT, loop.key, request), loop.key, request, "recorded", "item");
    expect(forgotten(done, boardWith(loop, unreadableOf("u")), null).accepted).toEqual(done.accepted);
  });

  it("出せなくなった再開と停止の失敗だけを忘れ、送っている間の物は残す", () => {
    const key = loopOf("scene1").key;
    const failed = replied(replied(NOTHING_SENT, key, restart, "not_started"), key, halt, "failed");
    expect(Object.keys(outdated(failed, boardOf("scene1")).sends)).toEqual([sendKey(key, halt)]);
    expect(Object.keys(outdated(failed, boardOf("scene4")).sends)).toEqual([sendKey(key, restart)]);
    const sending = sent(NOTHING_SENT, key, restart);
    expect(outdated(sending, boardOf("scene1"))).toEqual(sending);
  });
});

describe("今の対応待ちに無い下書き", () => {
  const loop = loopOf("scene2");
  const [turn] = themeOf(loop, "asking").turns;
  const question = turn?.kind === "question" ? turn.question.id : "";
  const lane = turn?.lane ?? "";
  const at = turn?.at ?? 0;
  const live = draftKey(loop.key, lane, question, at);
  const old = draftKey(loop.key, lane, question, at - 1);
  const elsewhere = draftKey("9", "r1/a", "q1", 1);
  const draft = { choice: "x", text: "t" };
  const written = [live, old, elsewhere].reduce((s, k) => drafted(s, k, draft), NOTHING_SENT);

  it("読み直しで、読めたループの終わった問いの下書きだけを消す", () => {
    expect(Object.keys(outdated(written, boardWith(loop)).drafts)).toEqual([live, elsewhere]);
  });

  it("読めないループの下書きは消さない", () => {
    expect(outdated(written, boardWith(unreadableOf(loop.key))).drafts).toBe(written.drafts);
  });
});

describe("同じレーンの名を持つ2つのループ", () => {
  const first = loopOf("scene2");
  const second = loopWith(first, { key: "other" });
  const both = boardWith(first, second);
  const [turn] = themeOf(first, "asking").turns;
  const lane = turn?.lane ?? "";
  const at = turn?.at ?? 0;
  const request: SendRequest = { kind: "answer", lane, at, question: "q", choice: "x", text: "" };

  it("送る鍵・飛んでいる鍵・番の鍵・下書きの鍵がループで分かれる", () => {
    expect(sendKey(first.key, request)).not.toBe(sendKey("other", request));
    expect(flightKey(first.key, request)).not.toBe(flightKey("other", request));
    expect(turnKey(first.key, lane, at)).not.toBe(turnKey("other", lane, at));
    expect(itemKey({ loop: first.key, lane })).not.toBe(itemKey({ loop: "other", lane }));
  });

  it("1つに答えても、もう1つの対応待ちは残る", () => {
    const done = replied(sent(NOTHING_SENT, first.key, request), first.key, request, "recorded", "item");
    const [a, b] = withAccepted(both, done.accepted).loops;
    expect(a).toMatchObject({ turns: first.turns - 1 });
    expect(b).toBe(second);
    const lost = unreadableOf("u");
    expect(withAccepted(boardWith(first, lost), done.accepted).loops[1]).toBe(lost);
  });

  it("受け付け中・停止の確かめの鍵は、ループごと", () => {
    expect(haltKey(first.key)).not.toBe(haltKey("other"));
    expect(isHaltKey(haltKey("other"))).toBe(true);
    expect(isHaltKey(turnKey(first.key, lane, at))).toBe(false);
  });
});

describe("ひとことの長さ", () => {
  it("書ける字数は、受ける側の上限と同じ", () => {
    const server = readFileSync("../../../internal/board/interface/boardhttp/send.go", "utf8");
    expect(/^\ttextLimit\s*=\s*(\d+)$/m.exec(server)?.[1]).toBe(String(ANSWER_LIMIT));
  });
});

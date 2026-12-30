import { describe, expect, it } from "vitest";
import type { Board, LoopBoard, Theme, ThemeDetail } from "@/contract/loop-board.types";
import type { OpenDetail } from "@/domain/open-detail";
import type { Route, Scope } from "@/domain/route";
import {
  drafted,
  draftKey,
  itemKey,
  NOTHING_SENT,
  replied,
  type SendingState,
  type SendRequest,
  sent,
} from "@/domain/sending";
import {
  type Ask,
  abandonOf,
  drawerView,
  isQuitting,
  requestOf,
  statusOf,
  type ThemeBody,
} from "@/domain/views/drawer.view";
import { boardWith, detailOf, JST_OFFSET, loopOf, loopWith, NOW, themeOf, unreadableOf } from "../support/boards";

const board = loopOf("scene2");
const asking = themeOf(board, "asking");
const scope: Scope = { kind: "loop", key: board.key };
const routeTo = (lane: string | null, loop = board.key): Route => ({
  scope,
  item: lane === null ? null : { loop, lane },
});
const view = (on: LoopBoard, lane: string | null, sending: SendingState = NOTHING_SENT) =>
  drawerView(boardWith(on), routeTo(lane), null, sending, JST_OFFSET);

const returned = detailOf("returned");
const asked = detailOf("asking");
const OPENED = { loop: "k", lane: "a" };
const loadedWith = (detail: ThemeDetail): OpenDetail => ({
  item: OPENED,
  theme: { load: "ok", data: detail },
  pulls: null,
});
const shown = (on: LoopBoard, detail: ThemeDetail, stop?: number) => {
  const route = routeTo(asking.lane);
  const at = stop === undefined ? route : { ...route, at: stop };
  return drawerView(boardWith(on), at, loadedWith(detail), NOTHING_SENT, JST_OFFSET);
};
const okBody = (body: ThemeBody | null | undefined): Extract<ThemeBody, { kind: "ok" }> => {
  if (body?.kind !== "ok") {
    throw new Error("道を読めていない");
  }
  return body;
};
const stationsOf = (on: LoopBoard, detail: ThemeDetail, stop?: number) =>
  okBody(shown(on, detail, stop)?.body).route.stations;

const changed = (change: Partial<Theme>): LoopBoard =>
  loopWith(board, { themes: board.themes.map((t) => (t.lane === asking.lane ? { ...t, ...change } : t)) });

const at = asking.turns[0]?.at ?? 0;
const abandon: SendRequest = { kind: "instruct", instruction: "abandon", lane: asking.lane, at };
const answer: SendRequest = { kind: "answer", lane: asking.lane, at, question: "q1", choice: "keep", text: "" };
const from = itemKey({ loop: board.key, lane: asking.lane });
const sentWith = (request: SendRequest, result: "recorded" | "gone" | "failed" | "refused"): SendingState =>
  replied(sent(NOTHING_SENT, board.key, request), board.key, request, result, from);

const pathed = (path: ThemeDetail["path"]): ThemeDetail => ({
  ...returned,
  path,
  handoffs: returned.handoffs.slice(0, path.filter((v) => v.state !== "ahead").length),
});

const notes = (on: LoopBoard, path: ThemeDetail["path"]): readonly string[] =>
  stationsOf(on, pathed(path)).map((s) => s.note.kind);

describe("引き出しの中身", () => {
  it("開く物が無ければ何も返さない", () => {
    expect(view(board, null)).toBeNull();
    expect(view(board, "r9/none")).toBeNull();
    expect(view(board, "round")).toBeNull();
    const lost: Board = boardWith(board, unreadableOf("u"));
    expect(drawerView(lost, routeTo(asking.lane, "u"), null, NOTHING_SENT, JST_OFFSET)).toBeNull();
    expect(drawerView(lost, routeTo(asking.lane, "nope"), null, NOTHING_SENT, JST_OFFSET)).toBeNull();
  });

  it("周の番があれば、路線図なしで周の引き出しを開く", () => {
    const round = view(loopWith(board, { roundTurns: asking.turns }), "round");
    expect(round).toMatchObject({ title: null, body: null, elsewhere: null, merge: null });
    expect(round?.panel?.kind).toBe("question");
  });

  it("駅の字は、済み・今・これからで分かれる", () => {
    const step = { step: "design", lap: 1, minutes: null, at: null } as const;
    const path: ThemeDetail["path"] = [
      { ...step, state: "done" },
      { ...step, step: "implement", state: "done", minutes: 6 },
      { ...step, step: "check", state: "here" },
      { ...step, step: "review", state: "ahead" },
      { ...step, step: "accept", state: "ahead", minutes: 3 },
      { ...step, step: "publish", state: "ahead", at: NOW },
    ];
    expect(notes(changed({ turns: [] }), path)).toEqual(["none", "took", "none", "none", "about", "from"]);
    expect(notes(changed({ turns: [], state: "abandoned" }), path)[2]).toBe("abandoned");
    const timed = path.map((v) => (v.state === "here" ? { ...v, at: NOW } : v));
    expect(notes(changed({}), timed)[2]).toBe("since");
    const [turn] = themeOf(board, "escalated").turns;
    expect(notes(changed({ turns: turn === undefined ? [] : [turn] }), path)[2]).toBe("tries");
  });

  it("受け付けは、道に出たテーマだけ駅の並びに足す", () => {
    const step = { lap: 1, minutes: null, at: null, state: "done" } as const;
    const path: ThemeDetail["path"] = [
      { ...step, step: "intake" },
      { ...step, step: "design" },
    ];
    const [first, second] = okBody(shown(board, pathed(path))?.body).route.wide.points;
    expect(first?.x).toBe(44);
    expect(second?.x).toBeCloseTo(44 + 472 / 6);
  });

  it("マージ待ちとマージ済みは、状態と PR を添える。下書きの PR は別の印", () => {
    const waiting = themeOf(board, "awaiting_merge");
    expect(view(board, waiting.lane)?.merge?.number).toBe(waiting.prs[0]?.number);
    expect(view(changed({ state: "merged", prs: [] }), asking.lane)?.merge).toMatchObject({
      number: null,
      url: null,
    });
    const prs = waiting.prs.map((pr) => ({ ...pr, state: "draft" as const }));
    expect(view(changed({ state: "awaiting_merge", prs }), asking.lane)?.merge?.mark.kind).toBe("draft");
  });

  it("完了の画面では引き出しを出さず、前の周の要求は進捗の引き出しで開ける", () => {
    const done: Route = { ...routeTo(asking.lane), view: "done" };
    expect(drawerView(boardWith(board), done, null, NOTHING_SENT, JST_OFFSET)).toBeNull();
    const old = loopWith(board, { themes: [], past: [{ ...asking, turns: [], state: "merged" }] });
    expect(view(old, asking.lane)?.merge?.mark.kind).toBe("merged");
  });

  it("送った後は、記録の様子に合わせて1行を出す", () => {
    const none = changed({ turns: [], state: "running" });
    const outcome = (on: LoopBoard, sending: SendingState) => view(on, asking.lane, sending)?.panel;
    expect(outcome(none, NOTHING_SENT)).toBeNull();
    expect(outcome(none, sentWith(answer, "recorded"))).toEqual({ kind: "sent", outcome: "resumed" });
    expect(outcome(none, sentWith(abandon, "recorded"))).toEqual({ kind: "sent", outcome: "resumed" });
    const closed = changed({ turns: [], state: "abandoned" });
    expect(outcome(closed, sentWith(abandon, "recorded"))).toEqual({ kind: "sent", outcome: "closed" });
    expect(outcome(none, sentWith(answer, "gone"))).toEqual({ kind: "sent", outcome: "gone" });
    const received = changed({ turns: [], state: "received" });
    expect(outcome(received, NOTHING_SENT)).toEqual({ kind: "sent", outcome: "waiting" });
  });

  it("前の番の失敗は出さず、ほかに番が無ければ「次を開く」も無い", () => {
    const failed = sentWith(answer, "failed");
    expect(statusOf(failed, board.key, [answer], at).failed).toBe("failed");
    expect(statusOf(failed, board.key, [answer], at + 1).failed).toBeNull();
    expect(statusOf(failed, board.key, [answer], null).failed).toBe("failed");
    const alone = loopWith(board, { themes: board.themes.filter((t) => t.lane === asking.lane) });
    expect(view(alone, asking.lane)?.next).toBeNull();
  });

  it("送っている間は、どの操作かを持つ", () => {
    const retry: SendRequest = { kind: "instruct", instruction: "retry", lane: asking.lane, at };
    for (const [request, busy] of [
      [retry, "retry"],
      [answer, "answer"],
    ] as const) {
      expect(statusOf(sent(NOTHING_SENT, board.key, request), board.key, [request], at).busy).toBe(busy);
    }
  });

  it("番が2つあれば、古い方を出す", () => {
    const turns = asking.turns.flatMap((t) => [{ ...t, at: t.at + 1 }, t]);
    const panel = view(changed({ turns }), asking.lane)?.panel;
    expect(panel?.kind === "question" ? panel.at : null).toBe(at);
  });

  it("合言葉で断られたときは、書いた字があっても同じ知らせ", () => {
    const refused = sentWith(answer, "refused");
    const failed = (sending: SendingState) => statusOf(sending, board.key, [answer], at).failed;
    expect(failed(refused)).toBe("refused");
    expect(failed(drafted(refused, "other", { choice: "a", text: "" }))).toBe("refused");
    expect(failed(drafted(refused, "other", { choice: "a", text: "字" }))).toBe("refused");
  });
});

describe("道と受け渡し", () => {
  const settled = changed({ turns: [], state: "running" });

  it("読めるまでは読み込みの様子だけを持つ", () => {
    const loads = [
      [null, "loading"],
      ["failed", "failed"],
      ["badShape", "badShape"],
      ["ok", "loading"],
    ] as const;
    for (const [given, load] of loads) {
      const open = given === null ? null : { item: OPENED, theme: { load: given, data: null }, pulls: null };
      const found = drawerView(boardWith(board), routeTo(asking.lane), open, NOTHING_SENT, JST_OFFSET);
      expect(found).toMatchObject({ body: { kind: "waiting", load }, elsewhere: null });
    }
  });

  it("見る駅は URL の番号で、範囲の外なら今の駅、今が無ければ最後の受け渡し", () => {
    const at = (detail: ThemeDetail, stop?: number) => okBody(shown(settled, detail, stop)?.body).handoff?.at;
    expect([at(returned), at(returned, 3), at(returned, 0), at(returned, 11), at(returned, -1)]).toEqual([
      10, 3, 0, 10, 10,
    ]);
    expect([at(asked), at(asked, 1), at(asked, 4)]).toEqual([3, 1, 3]);
    const given = pathed(asked.path.slice(0, 2));
    expect(okBody(shown(changed({ turns: [], state: "abandoned" }), given)?.body).handoff?.at).toBe(1);
  });

  it("済みも今も無い道では、受け渡しを持たない", () => {
    const ahead = pathed(asked.path.filter((v) => v.state === "ahead"));
    expect(okBody(shown(settled, ahead)?.body).handoff).toBeNull();
  });

  it("駅は番号つきの href と、選んでいるかどうかと、戻した理由を持つ。これからの駅は押せない", () => {
    const stations = stationsOf(settled, asked, 1);
    expect(stations.map((s) => s.href?.split("&at=")[1] ?? null)).toEqual(["0", "1", "2", "3", null, null]);
    expect(stations.map((s) => s.selected)).toEqual([false, true, false, false, false, false]);
    const backs = stationsOf(settled, returned).map((s) => s.back?.kind ?? null);
    expect(backs.slice(0, 7)).toEqual([null, null, null, "check", null, null, "findings"]);
  });

  it("受け入れの条件と、なぜ要るかを持つ", () => {
    const body = okBody(shown(settled, asked)?.body);
    expect(body.why).toBe(asked.why);
    expect(body.criteria).toBe(asked.criteria);
    expect(body.handoff?.did.phase).toBe("done");
  });

  it("対応待ちがあるのに別の駅を見ている間だけ、今のステップへ戻る先を持つ", () => {
    const here = `#loop=${board.key}&item=${encodeURIComponent(asking.lane)}`;
    expect(shown(board, asked, 1)?.elsewhere).toBe(here);
    expect(shown(board, asked, 3)?.elsewhere).toBeNull();
    expect(shown(board, asked)?.elsewhere).toBeNull();
    expect(shown(settled, asked, 1)?.elsewhere).toBeNull();
    expect(view(board, asking.lane)?.elsewhere).toBeNull();
  });
});

describe("どのループの引き出しか", () => {
  const other = loopWith(board, { key: "other", name: "別のループ" });
  const both = boardWith(board, other);
  const open = (route: Route, sending: SendingState = NOTHING_SENT) =>
    drawerView(both, route, null, sending, JST_OFFSET);

  it("ループとプロジェクトの名を持ち、範囲の外のループでも開く", () => {
    const found = open(routeTo(asking.lane, "other"));
    expect(found).toMatchObject({
      loop: "other",
      place: { project: board.project.name, loop: { kind: "named", name: "別のループ" } },
      href: `#loop=${board.key}&item=${encodeURIComponent(asking.lane)}&in=other`,
    });
    expect(found?.panel).toMatchObject({ kind: "question", item: { loop: "other", lane: asking.lane } });
  });

  it("次に開く番は、範囲のループの番から自分を除く", () => {
    expect(open(routeTo(asking.lane))?.next?.left).toBe(2);
    expect(open(routeTo(asking.lane, "other"))?.next?.left).toBe(3);
    const everywhere = open({ scope: { kind: "all" }, item: { loop: board.key, lane: asking.lane } });
    expect(everywhere?.next?.left).toBe(5);
  });

  it("同じレーンの名でも、送る様子と下書きは混ざらない", () => {
    const sending = replied(sent(NOTHING_SENT, board.key, answer), board.key, answer, "gone", from);
    expect(open(routeTo(asking.lane), sending)?.unrecorded).toBe("answer");
    expect(open(routeTo(asking.lane, "other"), sending)?.unrecorded).toBeNull();
    const mine = open(routeTo(asking.lane))?.panel;
    const theirs = open(routeTo(asking.lane, "other"))?.panel;
    if (mine?.kind !== "question" || theirs?.kind !== "question") {
      throw new Error("問いの引き出しでない");
    }
    expect(theirs.draftKey).not.toBe(mine.draftKey);
    const written = drafted(NOTHING_SENT, mine.draftKey, { choice: "keep", text: "字" });
    expect(open(routeTo(asking.lane), written)?.panel).toMatchObject({ choice: "keep", text: "字" });
    expect(open(routeTo(asking.lane, "other"), written)?.panel).toMatchObject({ text: "" });
  });
});

describe("引き出しから送る中身", () => {
  const twin = loopWith(board, { key: "twin" });
  const turnLane = asking.turns[0]?.lane ?? "";
  const answered = { kind: "answer", lane: turnLane, at, question: "q1", choice: "keep", text: "" };
  const askOn = (on: LoopBoard, lane: string, sending: SendingState = NOTHING_SENT): Ask => {
    const panel = drawerView(
      boardWith(loopWith(board, { key: "first" }), on),
      routeTo(lane, on.key),
      null,
      sending,
      JST_OFFSET,
    )?.panel;
    if (panel === undefined || panel === null || panel.kind === "sent") {
      throw new Error("対応待ちが無い");
    }
    return panel;
  };
  const recommending = (recommended: string): LoopBoard =>
    changed({
      turns: asking.turns.map((turn) =>
        turn.kind === "question" ? { ...turn, question: { ...turn.question, recommended } } : turn,
      ),
    });

  it("問いは、開いたループの番へ、選んだ案と書いた字を送る", () => {
    const written = drafted(NOTHING_SENT, draftKey("twin", turnLane, "q1", at), { choice: "keep", text: "字" });
    const ask = askOn(twin, asking.lane, written);
    expect(ask.item).toEqual({ loop: "twin", lane: asking.lane });
    expect(requestOf(ask)).toEqual({ ...answered, text: "字" });
  });

  it("案に無い値を選んだままの問いは送らない", () => {
    expect(requestOf(askOn(recommending("none"), asking.lane))).toBeNull();
    expect(requestOf(askOn(recommending("keep"), asking.lane))).toEqual(answered);
  });

  it("エスカレーションは、その番のもう一度を送る", () => {
    const { lane, turns } = themeOf(board, "escalated");
    const want = { kind: "instruct", instruction: "retry", lane: turns[0]?.lane, at: turns[0]?.at };
    expect(requestOf(askOn(board, lane))).toEqual(want);
  });

  it("やめるは見ている番だけに送り、番が替われば確認の窓を閉じる", () => {
    const ask = askOn(board, asking.lane);
    const later = askOn(changed({ turns: asking.turns.map((turn) => ({ ...turn, at: turn.at + 1 })) }), asking.lane);
    expect(abandonOf(ask)).toEqual({ ...abandon, lane: turnLane });
    expect([isQuitting(ask, ask.turnKey), isQuitting(later, ask.turnKey), isQuitting(ask, null)]).toEqual([
      true,
      false,
      false,
    ]);
  });
});

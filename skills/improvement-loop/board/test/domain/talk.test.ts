import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { LoopBoard, TalkReply } from "@/contract/loop-board.types";
import { openDetail, withDetail } from "@/domain/open-detail";
import { type Item, ROUND_LANE } from "@/domain/route";
import { type Addition, NOTHING_ADDED, type SteerDraft, targetKey } from "@/domain/steering";
import {
  askOf,
  type Desk,
  deskAdded,
  deskCarried,
  deskDrafted,
  draftSwapped,
  EMPTY_TALK,
  LINE_LIMIT,
  NOTHING_SAID,
  TALK_LIMIT,
  type Talk,
  talkRenewed,
  talkReplied,
  talkSent,
  talkStopped,
  talkTyped,
} from "@/domain/talk";
import { steerView } from "@/domain/views/steer.view";
import { holdsEnter, talkView } from "@/domain/views/talk.view";
import { boardWith, detailOf, JST_OFFSET, loopOf, loopWith } from "../support/boards";

const theme: Item = { loop: "k", lane: "r1/a" };
const other: Item = { loop: "k", lane: "r1/b" };
const round: Item = { loop: "k", lane: ROUND_LANE };
const later: Item = { loop: "l", lane: ROUND_LANE };
const key = targetKey(theme);
const draft: SteerDraft = { title: "", change: "変化", criteria: "- 一つ\n\n・二つ" };
const empty: Desk = { steering: NOTHING_ADDED, talk: NOTHING_SAID };

const talked = (at: Item, over: Partial<Talk>, desk: Desk = empty): Desk => ({
  ...desk,
  talk: { ...desk.talk, talks: { ...desk.talk.talks, [targetKey(at)]: { ...EMPTY_TALK, ...over } } },
});
const written = (at: Item, value: SteerDraft, desk: Desk = empty): Desk => ({
  ...desk,
  steering: { ...desk.steering, drafts: { ...desk.steering.drafts, [targetKey(at)]: value } },
});
const asked = (desk: Desk, at: Item = theme): Desk => {
  const ask = askOf(desk, at);
  return ask === null ? desk : talkSent(desk, ask);
};
const waiting = asked(written(theme, draft, talked(theme, { input: " 聞く " })));
const adding = (desk: Desk, at: Item = theme): Desk => ({
  ...desk,
  steering: { ...desk.steering, adds: { [targetKey(at)]: { kind: "sending" } } },
});
const reply = (change: string, criteria: readonly string[], title = "返事の題"): TalkReply => ({
  kind: "said",
  say: "答え",
  draft: { title, change, criteria },
});
const lost: TalkReply = { kind: "lost", result: "failed", why: null };
const talkAt = (desk: Desk, at: Item = theme): Talk | undefined => desk.talk.talks[targetKey(at)];
const draftAt = (desk: Desk, at: Item = theme): SteerDraft | undefined => desk.steering.drafts[targetKey(at)];

describe("書く", () => {
  it("字を置き、前の失敗の知らせと届いた様子を消す", () => {
    const failed = talkReplied(waiting, theme, lost);
    const noted: Desk = { ...failed, steering: { ...failed.steering, adds: { [key]: { kind: "added" } } } };
    const typed = talkTyped(noted, key, "次");
    expect(talkAt(typed)?.input).toBe("次");
    expect(typed.talk.waits).toEqual({});
    expect(typed.steering.adds).toEqual({});
  });

  it("待つ間と「追加する」を送っている間は何もしない", () => {
    expect(talkTyped(waiting, key, "")).toBe(waiting);
    const busy = adding(empty);
    expect(talkTyped(busy, key, "字")).toBe(busy);
  });

  it("何も残らない会話は置かず、空白だけの字は欄に残す", () => {
    expect(talkTyped(talkTyped(empty, key, "字"), key, "").talk.talks).toEqual({});
    expect(talkAt(talkTyped(empty, key, " "))?.input).toBe(" ");
  });
});

describe("送る", () => {
  it("前後の空白を除いた人の文を最後に付け、条件は欄の字のまま、要求には題を送らない", () => {
    const base = written(theme, { ...draft, title: "残り" }, talked(theme, { input: " 聞く " }));
    expect(askOf(base, theme)).toEqual({ item: theme, talk: [{ from: "human", text: "聞く" }], draft });
    expect(askOf(written(round, { ...draft, title: "題" }, talked(round, { input: "a" })), round)?.draft.title).toBe(
      "題",
    );
    expect(talkAt(waiting)?.input).toBe(" 聞く ");
    expect(waiting.talk.waits[key]).toEqual({ kind: "waiting" });
  });

  it("待つ間・空・字が多い・20往復・「追加する」を送っている間は何もしない", () => {
    const line = { from: "ai", text: "a" } as const;
    const full = talked(theme, { input: "a", lines: Array.from({ length: LINE_LIMIT }, () => line) });
    const long = talked(theme, { input: "a".repeat(TALK_LIMIT + 1) });
    const busy = adding(talked(theme, { input: "a" }));
    const ask = { item: theme, talk: [], draft };
    for (const desk of [waiting, talked(theme, { input: " \n " }), empty, full, long, busy]) {
      expect(askOf(desk, theme)).toBeNull();
      expect(talkSent(desk, ask)).toBe(desk);
    }
    expect(askOf(talked(theme, { input: "a".repeat(TALK_LIMIT) }), theme)).not.toBeNull();
    expect(
      askOf(talked(theme, { input: "a", lines: full.talk.talks[key]?.lines.slice(2) ?? [] }), theme),
    ).not.toBeNull();
  });

  it("送れない間の Enter は欄に渡さず、送れる間・改行・変換の途中は渡す", () => {
    const enter = { key: "Enter", shiftKey: false, composing: false };
    const holds = (over: Partial<Talk>, event = enter): boolean =>
      holdsEnter(
        talkView({
          desk: talked(theme, { input: "書いた字", ...over }),
          key,
          item: theme,
          sending: false,
          freeText: (text) => new FreeText(text),
        }),
        event,
      );
    const full = { lines: Array.from({ length: LINE_LIMIT }, () => ({ from: "ai", text: "a" }) as const) };
    expect([holds(full), holds({ input: "a".repeat(TALK_LIMIT + 1) }), holds({ input: " " })]).toEqual([
      true,
      true,
      true,
    ]);
    expect(holds({})).toBe(false);
    for (const over of [{ key: "a" }, { shiftKey: true }, { composing: true }]) {
      expect(holds(full, { ...enter, ...over })).toBe(false);
    }
  });
});

describe("返事", () => {
  it("人の文と AI の文を足し、下書きを返事の物に替えて、違う欄だけを覚える", () => {
    const got = talkReplied(waiting, theme, reply("変化", ["一つ\n  目", " ", "二つ"]));
    expect(talkAt(got)).toEqual({
      lines: [
        { from: "human", text: "聞く" },
        { from: "ai", text: "答え" },
      ],
      input: "",
      before: draft,
      mended: ["criteria"],
    });
    expect(draftAt(got)).toEqual({ title: "", change: "変化", criteria: "一つ 目\n二つ" });
    expect(got.talk.waits).toEqual({});
  });

  it("進行中の要求は題を替えず、次の周は替える", () => {
    expect(draftAt(talkReplied(waiting, theme, reply("新", [])))?.title).toBe("");
    const next = asked(talked(round, { input: "a" }), round);
    const got = talkReplied(next, round, reply("", [], "新しい題"));
    expect(draftAt(got, round)?.title).toBe("新しい題");
    expect(talkAt(got, round)?.mended).toEqual(["title"]);
  });

  it("次の周の題の中の改行などの制御文字は空白にする", () => {
    const next = asked(talked(round, { input: "a" }), round);
    const titleOf = (title: string): string | undefined =>
      draftAt(talkReplied(next, round, reply("変化", [], title)), round)?.title;
    expect(titleOf("音を\n  選べる")).toBe("音を 選べる");
    expect(titleOf("\r\n音を\r選べる\n")).toBe("音を 選べる");
    expect(titleOf("\u0085")).toBe("");
  });

  it("前後の空白のほかが同じなら下書きと戻り先を替えず、直した欄は空にする", () => {
    const first = talkReplied(waiting, theme, reply("新", ["一つ"]));
    const again = asked(talkTyped(first, key, "なぜ"));
    const got = talkReplied(again, theme, reply(" 新 ", ["一つ"]));
    expect(talkAt(got)).toMatchObject({ before: draft, mended: [] });
    expect(draftAt(got)).toBe(draftAt(first));
    const blank = talkReplied(asked(talked(theme, { input: "a" })), theme, reply("", []));
    expect(blank.steering.drafts).toEqual({});
  });

  it("条件の違いが箇条の字だけなら、直したことにせず、人の書いた形のまま残す", () => {
    const got = talkReplied(waiting, theme, reply("新", ["一つ", "二つ"]));
    expect(talkAt(got)?.mended).toEqual(["change"]);
    expect(draftAt(got)).toEqual({ ...draft, change: "新" });
  });

  it("通らなければ訳を置き、字は残す。待っていなければどの返りも捨てる", () => {
    const failed = talkReplied(waiting, theme, lost);
    expect(failed.talk.waits[key]).toEqual({ kind: "lost", result: "failed", why: null });
    expect(talkAt(failed)?.input).toBe(" 聞く ");
    expect(talkReplied(failed, theme, reply("新", []))).toBe(failed);
    expect(talkReplied(empty, theme, lost)).toBe(empty);
  });

  it("やめると字を残して待ちを消す。待っていなければ何もしない", () => {
    const stopped = talkStopped(waiting, key);
    expect(stopped.talk.waits).toEqual({});
    expect(talkAt(stopped)?.input).toBe(" 聞く ");
    expect(talkStopped(stopped, key)).toBe(stopped);
  });
});

describe("1つ前へ戻す・新しく始める", () => {
  const got = talkReplied(waiting, theme, reply("新", ["一つ"]));

  it("今の下書きと1つ前を入れ替え、続けて2回で戻る", () => {
    const back = draftSwapped(got, key);
    expect(draftAt(back)).toEqual(draft);
    expect(talkAt(back)).toMatchObject({ before: draftAt(got), mended: [] });
    expect(draftAt(draftSwapped(back, key))).toEqual(draftAt(got));
  });

  it("待つ間・「追加する」を送っている間・戻り先が無いときは何もしない", () => {
    for (const desk of [asked(talkTyped(got, key, "a")), adding(got), waiting, empty]) {
      expect(draftSwapped(desk, key)).toBe(desk);
    }
    const cleared = { ...got, steering: NOTHING_ADDED };
    expect(talkAt(draftSwapped(cleared, key))?.before).toEqual({ title: "", change: "", criteria: "" });
  });

  it("新しく始めると文と戻り先が消え、字と下書きは残る。待つ間は何もしない", () => {
    const renewed = talkRenewed(talkTyped(got, key, "次"), key);
    expect(talkAt(renewed)).toEqual({ ...EMPTY_TALK, input: "次" });
    expect(draftAt(renewed)).toEqual(draftAt(got));
    expect(talkRenewed(got, key).talk.talks).toEqual({});
    for (const desk of [waiting, adding(got), empty]) {
      expect(talkRenewed(desk, key)).toBe(desk);
    }
  });

  it("人が直した欄は「直した」から外す。待つ間と送っている間は受けない", () => {
    const both = talkReplied(waiting, theme, reply("新", ["新条件"]));
    const edited = deskDrafted(both, key, { title: "", change: "人", criteria: "新条件" });
    expect(talkAt(edited)?.mended).toEqual(["criteria"]);
    expect(deskDrafted(empty, key, draft).talk).toBe(NOTHING_SAID);
    for (const desk of [waiting, adding(got)]) {
      expect(deskDrafted(desk, key, draft)).toBe(desk);
    }
  });
});

describe("宛先を替える", () => {
  const had = written(theme, draft, talked(theme, { lines: [{ from: "ai", text: "a" }], before: draft, input: "次" }));

  it("下書きと会話を一緒に移し、戻り先と直した欄は捨てる", () => {
    const got = deskCarried(had, theme, other);
    expect(got.steering.drafts).toEqual({ [targetKey(other)]: draft });
    expect(got.talk.talks).toEqual({ [targetKey(other)]: { ...EMPTY_TALK, lines: talkAt(had)?.lines, input: "次" } });
  });

  it("会話だけでも移り、下書きだけでも移る", () => {
    const only = talked(theme, { input: "a" });
    const busy: Desk = { ...only, steering: { drafts: {}, adds: { [targetKey(other)]: { kind: "added" } } } };
    const got = deskCarried(busy, theme, other);
    expect(talkAt(got, other)?.input).toBe("a");
    expect(got.steering.adds).toEqual({});
    const drafts = deskCarried(written(theme, draft), theme, other);
    expect(draftAt(drafts, other)).toEqual(draft);
    expect(drafts.talk).toBe(NOTHING_SAID);
  });

  it("題だけが元に残る下書きでも、会話は移る", () => {
    const title: SteerDraft = { title: "題", change: "", criteria: "" };
    const got = deskCarried(written(round, title, talked(round, { input: "a" })), round, theme);
    expect(draftAt(got, round)).toEqual(title);
    expect(talkAt(got, theme)?.input).toBe("a");
    expect(deskCarried(written(round, title), round, later).steering.drafts).toEqual({ [targetKey(later)]: title });
  });

  it("どちらかが待つ間・行き先に会話か下書きがあるとき・移す物が無いときは何もしない", () => {
    const cases: readonly Desk[] = [
      waiting,
      asked(talked(other, { input: "a" }, had), other),
      talked(other, { input: "a" }, had),
      talked(other, { lines: [{ from: "ai", text: "a" }] }, had),
      written(other, draft, had),
      adding(had),
      adding(had, other),
      empty,
      talked(theme, { input: " " }),
    ];
    for (const desk of cases) {
      expect(deskCarried(desk, theme, other)).toBe(desk);
    }
    expect(deskCarried(had, theme, theme)).toBe(had);
    expect(deskCarried(had, null, other)).toBe(had);
  });
});

describe("「追加する」が届く", () => {
  const add: Addition = { kind: "steer", item: theme, text: "字" };
  const had = talkReplied(waiting, theme, reply("新", []));

  it("下書きと会話を消し、通らなければ残す", () => {
    const got = deskAdded(had, add, "recorded");
    expect(got.talk).toEqual(NOTHING_SAID);
    expect(got.steering.drafts).toEqual({});
    expect(deskAdded(had, add, "full").talk).toBe(had.talk);
    expect(deskAdded(had, { kind: "cancel", loop: "k", name: "n" }, "recorded").talk).toBe(had.talk);
  });
});

describe("会話の見せる形", () => {
  const base = loopOf("scene1");
  const [seed] = base.themes;
  const loopNamed = (name: string, talks: boolean): LoopBoard =>
    loopWith(base, {
      key: name,
      talks,
      nextRound: true,
      themes: seed === undefined ? [] : [{ ...seed, lane: "r1/a", state: "running" }],
    });
  const loop = loopNamed("k", true);
  const view = (desk: Desk, item: Item | null = theme, loops: readonly LoopBoard[] = [loop], refused = "") =>
    steerView(boardWith(...loops), {
      route: { scope: { kind: "all" }, view: "steer", item },
      detail:
        refused === "" || item === null
          ? null
          : withDetail(openDetail(item, false), {
              item,
              theme: { kind: "ok", detail: detailOf("returned", { steering: { items: [], refused } }) },
              pulls: null,
            }),
      ...desk,
      from: null,
      offset: JST_OFFSET,
      heading: "条件",
      freeText: (text) => new FreeText(text),
    });

  it("初めの1文は宛先で替わり、宛先が無ければ閉じる", () => {
    expect(view(empty).talk).toMatchObject({ opening: "theme", closed: false, ask: null, lines: [], renews: false });
    expect(view(empty, round).talk?.opening).toBe("round");
    expect(view(empty, null).talk).toMatchObject({ opening: "none", closed: true, ask: null });
  });

  it("待つ間は送った字を最後に並べ、入力欄を空にして、「追加する」を止める", () => {
    const got = view(waiting);
    expect(got.talk).toMatchObject({ waiting: true, input: "", ask: null, lost: null });
    expect(got.talk?.lines).toEqual([{ id: "line-1", from: "human", text: new FreeText("聞く") }]);
    expect(got).toMatchObject({ frozen: true, addition: null, swaps: false, mended: [] });
    expect(view(written(theme, draft)).addition).not.toBeNull();
  });

  it("返事の後は、直した欄と戻り先と新しく始めるを出し、失敗は訳を出す", () => {
    const got = view(talkReplied(waiting, theme, reply("新", [])));
    expect(got).toMatchObject({ mended: ["change", "criteria"], swaps: true, frozen: false });
    expect(got.talk).toMatchObject({ mended: true, renews: true, waiting: false, full: false, over: 0 });
    expect(view(talkReplied(waiting, theme, lost)).talk).toMatchObject({
      lost: { result: "failed", why: null },
      input: " 聞く ",
    });
    const line = { from: "ai", text: "a".repeat(500) } as const;
    const long = talked(theme, { input: "a", lines: Array.from({ length: LINE_LIMIT }, () => line) });
    expect(view(long).talk).toMatchObject({ full: true, over: 2001, ask: null });
  });

  it("送れない訳のある宛先でも会話はできる。「追加する」を送っている間は閉じる", () => {
    const typed = talked(theme, { input: "a" });
    const refused = view(typed, theme, [loop], "closed");
    expect(refused.refused).toBe("closed");
    expect(refused.talk).toMatchObject({ closed: false });
    expect(refused.talk?.ask).not.toBeNull();
    const busy = view(adding(typed));
    expect(busy.talk).toMatchObject({ closed: true, ask: null });
    expect(busy.frozen).toBe(true);
  });

  it("会話できないループと、選べる宛先が1つも無いときは、会話の形にしない", () => {
    const quiet = loopNamed("q", false);
    expect(view(empty, { loop: "q", lane: "r1/a" }, [quiet, loop]).talk).toBeNull();
    expect(view(empty, null, [quiet]).talk).toBeNull();
    expect(view(empty, null, [quiet, loop]).talk).not.toBeNull();
    const none = loopWith(loop, { nextRound: false, themes: [] });
    expect(view(empty, null, [none]).talk).toBeNull();
    expect(view(talked(theme, { input: "a" }), { loop: "x", lane: "r1/a" }, [none]).talk).toBeNull();
    expect(view(adding(empty), { loop: "q", lane: "r1/a" }, [quiet])).toMatchObject({ talk: null, frozen: false });
  });

  it("会話か書きかけの文のある宛先は、足せなくなっても一覧に残す。空白だけなら残さない", () => {
    const gone = loopWith(loop, { nextRound: false, themes: [] });
    const lanes = (desk: Desk) => view(desk, null, [gone]).groups.flatMap((g) => g.targets.map((t) => t.item.lane));
    expect(lanes(talked(round, { input: "a" }))).toEqual([ROUND_LANE]);
    expect(lanes(talked(round, { lines: [{ from: "ai", text: "a" }] }))).toEqual([ROUND_LANE]);
    expect(lanes(talked(round, { input: " " }))).toEqual([]);
  });
});

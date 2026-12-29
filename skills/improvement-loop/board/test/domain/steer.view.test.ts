import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { Board, LoopBoard, Theme } from "@/contract/loop-board.types";
import { openDetail, withDetail } from "@/domain/open-detail";
import { formatRoute, ROUND_LANE, type Route, type Scope } from "@/domain/route";
import { itemKey, NOTHING_SENT } from "@/domain/sending";
import { NOTHING_ADDED, type SteerDraft, type SteeringState, targetKey } from "@/domain/steering";
import { NOTHING_SAID } from "@/domain/talk";
import { drawerView } from "@/domain/views/drawer.view";
import { headView } from "@/domain/views/head.view";
import { kanbanView } from "@/domain/views/kanban.view";
import { navView } from "@/domain/views/nav.view";
import { isSteerable, type SteerView, steerHref, steerView } from "@/domain/views/steer.view";
import { boardWith, detailOf, JST_OFFSET, loopWith, runningRound, UNASKED, unreadableOf } from "../support/boards";

const all: Scope = { kind: "all" };
const [found] = runningRound().loops;
if (found?.kind !== "read") {
  throw new Error("見本が読めない");
}
const loop: LoopBoard = found;
const board = boardWith(loop);

const lanesBy = (state: Theme["state"]): string => loop.themes.find((t) => t.state === state)?.lane ?? "";
const running = { loop: loop.key, lane: lanesBy("running") };
const merging = { loop: loop.key, lane: lanesBy("awaiting_merge") };
const round = { loop: loop.key, lane: ROUND_LANE };
const draft: SteerDraft = { title: "題", change: "変化", criteria: "一つ" };

const drafted = (item: typeof running, over: Partial<SteeringState> = {}): SteeringState => ({
  drafts: { [itemKey(item)]: draft },
  adds: {},
  ...over,
});

type Look = Partial<Parameters<typeof steerView>[1]>;

const at = (item: Route["item"], look: Look = {}, on: Board = board, scope: Scope = all): SteerView =>
  steerView(on, {
    route: { scope, view: "steer", item },
    detail: null,
    steering: NOTHING_ADDED,
    from: null,
    offset: JST_OFFSET,
    heading: "条件",
    talk: NOTHING_SAID,
    freeText: (text) => new FreeText(text),
    ...look,
  });

const detailFor = (item: typeof running, over: Record<string, unknown> = {}) =>
  withDetail(openDetail(item, false), {
    item,
    theme: { kind: "ok", detail: detailOf("returned", over) },
    pulls: null,
  });

const lanes = (view: SteerView): readonly (readonly string[])[] =>
  view.groups.map((g) => g.targets.map((t) => t.item.lane));

describe("追加できる要求", () => {
  it("終わった物とマージ待ちには足せない", () => {
    const states: readonly Theme["state"][] = ["merged", "abandoned", "awaiting_merge", "running", "asking"];
    const [seed] = loop.themes;
    expect(states.map((state) => seed !== undefined && isSteerable({ ...seed, state }))).toEqual([
      false,
      false,
      false,
      true,
      true,
    ]);
  });
});

describe("宛先の一覧", () => {
  const open = loop.themes.filter(isSteerable).map((t) => t.lane);

  it("ループごとに次の周、足せる要求の順で、宛先を選んでいなければ何も出さない", () => {
    const view = at(null);
    expect(lanes(view)).toEqual([[ROUND_LANE, ...open]]);
    expect(view).toMatchObject({ key: "", target: null, place: null, now: null, refused: null, round: null });
    expect(view).toMatchObject({ lack: { kind: "target" }, addition: null, seen: null });
    expect(view.back).toBe(formatRoute({ scope: all, item: null }));
  });

  it("宛先には、状態の印とステップと回が付く", () => {
    const view = at(running);
    const [target] = view.groups.flatMap((g) => g.targets).filter((t) => t.id === itemKey(running));
    expect(view.target).toEqual(target);
    expect(view.target?.mark).not.toBeNull();
    expect(view.target?.stop?.name).not.toBe("");
    const later = loopWith(loop, { themes: loop.themes.map((t) => ({ ...t, lap: 2 })) });
    expect(at(running, {}, boardWith(later)).target?.stop?.lap).toBe(2);
    expect(view.place).toEqual({ project: loop.project.name, loop: { kind: "named", name: loop.name } });
  });

  it("選んでいる宛先は、マージ待ちになっても、次の周が無くなっても残す", () => {
    expect(lanes(at(merging))[0]).toContain(merging.lane);
    expect(lanes(at(null))[0]).not.toContain(merging.lane);
    const last = boardWith(loopWith(loop, { nextRound: false }));
    expect(lanes(at(round, {}, last))[0]).toContain(ROUND_LANE);
    expect(lanes(at(running, {}, last))[0]).not.toContain(ROUND_LANE);
  });

  it("書きかけのある宛先は、選んでいなくても、足せなくなっても残す。空白だけなら残さない", () => {
    const last = boardWith(loopWith(loop, { nextRound: false }));
    for (const item of [merging, round]) {
      expect(lanes(at(null, { steering: drafted(item) }, last))[0]).toContain(item.lane);
      const blank = { drafts: { [itemKey(item)]: { title: " ", change: "", criteria: "\n" } }, adds: {} };
      expect(lanes(at(null, { steering: blank }, last))[0]).not.toContain(item.lane);
    }
    const moved = loopWith(loop, { themes: [], past: loop.themes });
    expect(lanes(at(null, { steering: drafted(merging) }, boardWith(moved)))).toEqual([[ROUND_LANE, merging.lane]]);
  });

  it("範囲の外のループの宛先は、そのまとまりを足す。前の周の要求も選んでいれば出す", () => {
    const other = loopWith(loop, { key: "other", past: [] });
    const two = boardWith(loop, other);
    const view = at(running, {}, two, { kind: "loop", key: "other" });
    expect(view.groups.map((g) => g.key)).toEqual(["other", loop.key]);
    const moved = loopWith(loop, { themes: [], past: loop.themes });
    expect(lanes(at(merging, {}, boardWith(moved)))).toEqual([[ROUND_LANE, merging.lane]]);
  });

  it("宛先の無いループは出さず、板に無い宛先は URL の下書きを見せる", () => {
    const quiet = loopWith(loop, { key: "quiet", themes: [], past: [], nextRound: false });
    expect(at(null, {}, boardWith(quiet)).groups).toEqual([]);
    for (const item of [
      { loop: loop.key, lane: "none" },
      { loop: "none", lane: "r1/a" },
      { loop: "bad", lane: "r1/a" },
    ]) {
      const view = at(item, { steering: drafted(item) }, boardWith(loop, unreadableOf("bad")));
      expect(view).toMatchObject({ target: null, key: itemKey(item), draft, lack: { kind: "target" } });
      expect(view.addition).toBeNull();
      expect(view.seen).toBeNull();
    }
  });
});

describe("選んだ宛先のいまと、送れるか", () => {
  it("次の周は、置いてある要求を並べ、次の周が無ければ断る", () => {
    const view = at(round);
    expect(view.now).toMatchObject({ kind: "round", queued: [{ id: loop.queued[0]?.name }] });
    expect(view.refused).toBeNull();
    const last = at(round, {}, boardWith(loopWith(loop, { nextRound: false })));
    expect(last).toMatchObject({ refused: "no_round", round: null });
  });

  it("theme.json を読めていない間は、読み込みの様子を出し、送るのは止めない", () => {
    expect(at(running).now).toEqual({ kind: "waiting", load: "loading" });
    const opened = openDetail(running, false);
    expect(at(running, { detail: opened }).now).toEqual({ kind: "waiting", load: "loading" });
    for (const kind of ["failed", "badShape", "newerSchema"] as const) {
      const detail = withDetail(opened, { item: running, theme: { kind }, pulls: null });
      const view = at(running, { detail, steering: drafted(running) });
      expect(view.now).toEqual({ kind: "waiting", load: kind });
      expect(view.addition).toEqual({ kind: "steer", item: running, text: "変化\n\n条件:\n- 一つ" });
    }
    const broken = opened === null ? null : { ...opened, theme: { load: "ok" as const, data: null } };
    expect(at(running, { detail: broken }).now).toEqual({ kind: "waiting", load: "loading" });
  });

  it("読めたら、前の指定を番号つきで、受け入れの条件と並べる", () => {
    const view = at(running, { detail: detailFor(running) });
    expect(view.now).toMatchObject({
      kind: "theme",
      added: [
        { id: "steer-1", done: true },
        { id: "steer-2", done: false },
      ],
    });
    expect(view.now?.kind === "theme" ? view.now.criteria : null).not.toBeNull();
  });

  for (const refused of ["unknown", "closed", "publishing", "full", "old_runner"] as const) {
    it(`配る側の断り ${refused} は押せなくし、次の周に替えられる`, () => {
      const detail = detailFor(running, { steering: { items: [], refused } });
      const steering = drafted(running, { adds: { [itemKey(running)]: { kind: "failed", result: refused } } });
      const view = at(running, { detail, steering });
      expect(view).toMatchObject({ refused, round, addition: null, adding: null });
      const last = boardWith(loopWith(loop, { nextRound: false }));
      expect(at(running, { detail }, last).round).toBeNull();
    });
  }

  it("断りと違う訳の失敗と、届いた様子は出す。送っている間は押せない", () => {
    const detail = detailFor(running, { steering: { items: [], refused: "closed" } });
    const failed = { kind: "failed", result: "failed" } as const;
    const key = itemKey(running);
    expect(at(running, { detail, steering: drafted(running, { adds: { [key]: failed } }) }).adding).toEqual(failed);
    const sent = drafted(running, { adds: { [key]: { kind: "sending" } } });
    expect(at(running, { steering: sent })).toMatchObject({ addition: null, adding: { kind: "sending" } });
    const done = drafted(running, { adds: { [key]: { kind: "added" } } });
    expect(at(running, { steering: done }).adding).toEqual({ kind: "added" });
  });

  it("書いていなければ足りない物を出し、次の周は要求になる", () => {
    expect(at(running)).toMatchObject({ lack: { kind: "empty" }, addition: null });
    expect(at(round, { steering: drafted(round) }).addition).toEqual({
      kind: "request",
      loop: loop.key,
      title: "題",
      body: "変化\n\n条件:\n- 一つ",
    });
    expect(targetKey(null)).toBe("");
  });

  it("戻る先は開く前の所で、無ければ要求は引き出し、次の周は進捗", () => {
    const from: Route = { scope: all, view: "done", item: null };
    expect(at(running, { from }).back).toBe(formatRoute(from));
    const drawer = formatRoute({ scope: all, item: running });
    expect(at(running)).toMatchObject({ back: drawer, seen: drawer });
    const progress = formatRoute({ scope: all, item: null });
    expect(at(round)).toMatchObject({ back: progress, seen: progress });
  });
});

describe("頭の行と引き出しの行き先", () => {
  const steer = (item: Route["item"], scope: Scope = all): string => formatRoute({ scope, view: "steer", item });

  it("次の周が1つなら宛先にし、2つ以上か進行中の要求だけなら選ばず、無ければ出さない", () => {
    expect(steerHref(board, all)).toBe(steer(round));
    expect(steerHref(boardWith(loop, loopWith(loop, { key: "other" })), all)).toBe(steer(null));
    expect(steerHref(boardWith(loopWith(loop, { nextRound: false })), all)).toBe(steer(null));
    const none = loopWith(loop, { nextRound: false, themes: [] });
    expect(steerHref(boardWith(none), all)).toBeNull();
    expect(headView(board, all, JST_OFFSET).steer).toBe(steer(round));
  });

  it("引き出しは足せる要求にだけ行き先を持ち、追加の指定の画面では開かない", () => {
    const drawer = (item: typeof running, view?: "steer") =>
      drawerView(board, { scope: all, item, ...(view ? { view } : {}) }, null, NOTHING_SENT, JST_OFFSET);
    expect(drawer(running)?.steer).toBe(steer(running));
    expect(drawer(merging)?.steer).toBeNull();
    expect(drawer(running, "steer")).toBeNull();
    const [turn] = loop.themes.flatMap((t) => t.turns);
    const roundAsk = loopWith(loop, { roundTurns: turn ? [{ ...turn, lane: ROUND_LANE }] : [] });
    const view = drawerView(boardWith(roundAsk), { scope: all, item: round }, null, NOTHING_SENT, JST_OFFSET);
    expect(view?.steer).toBeNull();
  });

  it("左の一覧は、追加の指定の画面からは進捗へ移り、完了は保つ", () => {
    expect(navView(board, all, [], JST_OFFSET, "steer").all.href).toBe(formatRoute({ scope: all, item: null }));
    expect(navView(board, all, [], JST_OFFSET, "done").all.href).toBe(
      formatRoute({ scope: all, view: "done", item: null }),
    );
  });
});

describe("カンバンの追加の指定と次の周へ回す要求", () => {
  const columns = (on: LoopBoard) => kanbanView([on], all, JST_OFFSET, [], UNASKED);

  it("受け付けの列に、受け付け中、次の周へ回す、要求の順で出し、列の数は受け付け中を数えない", () => {
    const intake = loopWith(loop, {
      round: { ...loop.round, phase: "intake" },
      themes: loop.themes.slice(0, 1).map((t) => ({ ...t, state: "waiting" as const, started: false })),
    });
    const [first] = columns(intake);
    expect(first?.cards.map((c) => c.kind)).toEqual(["intake", "queued", "work"]);
    expect(first?.count).toBe(2);
    expect(first?.cards[1]).toMatchObject({
      kind: "queued",
      day: { year: 2026, month: 12, day: 22 },
      unread: false,
      queued: { loop: loop.key, name: "2026-12-22-board-1.md" },
      key: JSON.stringify(["cancel", loop.key, "2026-12-22-board-1.md"]),
    });
  });

  it("次の周が無ければ、読まれないと分かる", () => {
    const [first] = columns(loopWith(loop, { nextRound: false }));
    expect(first?.cards[0]).toMatchObject({ kind: "queued", unread: true });
  });

  it("まだ取り込んでいない指定の数を、どの状態でも下の行の最後に足す", () => {
    const states: readonly Theme["state"][] = ["running", "asking", "waiting"];
    for (const state of states) {
      const themes = loop.themes.slice(0, 1).map((t) => ({ ...t, state, started: false, steers: 3 }));
      const cards = columns(loopWith(loop, { themes, queued: [] })).flatMap((c) => c.cards);
      const feet = cards.flatMap((c) => (c.kind === "work" ? [c.foot.at(-1)] : []));
      expect(feet).toEqual([{ kind: "steers", count: 3 }]);
    }
  });
});

import { describe, expect, it } from "vitest";
import type { LoopBoard, Theme } from "@/contract/loop-board.types";
import type { Scope } from "@/domain/route";
import { loopsIn } from "@/domain/scope";
import { itemKey } from "@/domain/sending";
import {
  type Card,
  type ColumnId,
  type ColumnView,
  columnOf,
  foldsView,
  kanbanView,
  type WorkCard,
} from "@/domain/views/kanban.view";
import { boardOf, JST_OFFSET, loopOf, loopWith, pullWith, runnerWith, themeOf, UNASKED } from "../support/boards";

const all: Scope = { kind: "all" };
const scene1 = loopOf("scene1");

const view = (loop: LoopBoard, unfolded: readonly ColumnId[] = []): readonly ColumnView[] =>
  kanbanView([loop], { kind: "loop", key: loop.key }, JST_OFFSET, unfolded, UNASKED);

const cards = (columns: readonly ColumnView[]): readonly Card[] => columns.flatMap((c) => c.cards);
const column = (columns: readonly ColumnView[], id: ColumnId): ColumnView | undefined =>
  columns.find((c) => c.id === id);

const laneOf = (card: Card): string =>
  card.kind === "intake" || card.kind === "queued" ? "" : (card.href.split("item=")[1]?.split("&")[0] ?? "");

const seed = themeOf(scene1, "running");
const theme = (lane: string, over: Partial<Theme>): Theme => ({ ...seed, lane, ...over });
const holding = (...themes: readonly Theme[]): LoopBoard => loopWith(scene1, { themes: [...themes] });

const work = (over: Partial<Theme>): WorkCard => {
  const [card] = cards(view(holding(theme("a", over))));
  if (card?.kind !== "work") {
    throw new Error("仕事のカードでない");
  }
  return card;
};

describe("5つの列", () => {
  it("いつも5列で、見本ごとの件数", () => {
    const counts = [1, 2, 5, 6, 7].map((n) => view(loopOf(`scene${String(n)}`)).map((c) => c.count));
    expect(counts).toEqual([
      [2, 0, 2, 3, 1],
      [1, 1, 2, 3, 1],
      [0, 0, 0, 0, 8],
      [0, 0, 0, 0, 0],
      [0, 0, 0, 0, 0],
    ]);
  });

  it("始めていない空き待ちは受け付け、始めた物は今のステップの列", () => {
    const at = (over: Partial<Theme>): ColumnId => columnOf(theme("a", over));
    expect(at({ state: "waiting", started: false, step: "design" })).toBe("intake");
    expect(at({ state: "waiting", started: true, step: "design" })).toBe("design");
    expect(at({ state: "running", started: true, step: "intake" })).toBe("design");
    expect(at({ step: "implement" })).toBe("implement");
    for (const step of ["check", "review", "accept", "publish", "retro"] as const) {
      expect(at({ step })).toBe("checkAndReview");
    }
    expect(at({ state: "awaiting_merge", step: "publish" })).toBe("merge");
  });
});

describe("状態の字の種類", () => {
  it("まとめた列は、動いているステップで見分ける", () => {
    const mark = (over: Partial<Theme>) => work({ state: "running", lap: 1, ...over }).mark;
    expect(mark({ step: "check" })).toEqual({ kind: "checking", tone: "now" });
    expect(mark({ step: "review", lap: 2 })).toEqual({ kind: "reviewing", tone: "now" });
    expect(mark({ step: "accept" })).toEqual({ kind: "accepting", tone: "now" });
    expect(mark({ step: "publish" })).toEqual({ kind: "publishing", tone: "now" });
    expect(mark({ step: "implement", lap: 2 })).toEqual({ kind: "redoing", tone: "now" });
    expect(mark({ step: "review", state: "waiting" })).toEqual({ kind: "waiting", tone: "mute" });
    expect(mark({ step: "design", state: "waiting", started: false })).toEqual({ kind: "notStarted", tone: "mute" });
  });
});

describe("下の行", () => {
  const slices = { done: 1, total: 3 };
  const forecast = { at: Date.parse("2026-12-22T06:10:00Z"), minutes: null } as const;

  it("やり直し・スライス・見込みの順に並ぶ", () => {
    expect(work({ step: "implement", lap: 3, slices, forecast }).foot).toEqual([
      { kind: "redo", lap: 3 },
      { kind: "slice", at: 2, total: 3 },
      { kind: "eta", eta: { kind: "at", clock: "15:10" } },
    ]);
  });

  it("スライスは実装の列で2本以上のときだけ。済んだ本数の次は全部の本数を超えない", () => {
    const foot = (over: Partial<Theme>) => work({ lap: 1, forecast: null, ...over }).foot.map((f) => f.kind);
    expect(foot({ step: "implement", slices: { done: 0, total: 1 } })).toEqual(["since"]);
    expect(foot({ step: "implement", slices: null })).toEqual(["since"]);
    expect(foot({ step: "review", slices })).toEqual(["since"]);
    expect(work({ step: "implement", lap: 1, slices: { done: 3, total: 3 } }).foot[0]).toEqual({
      kind: "slice",
      at: 3,
      total: 3,
    });
  });

  it("見込みは残りの長さでもよく、無ければ動いている物だけ始まりの時刻", () => {
    const remaining = work({ step: "design", lap: 1, forecast: { at: null, minutes: 26 } }).foot;
    expect(remaining).toEqual([{ kind: "eta", eta: { kind: "in", span: { unit: "minutes", count: 26 } } }]);
    expect(work({ step: "design", lap: 1, forecast: null }).foot).toEqual([{ kind: "since", clock: "09:08" }]);
    expect(work({ step: "design", lap: 1, forecast: null, state: "paused" }).foot).toEqual([]);
  });

  it("対応待ちは答えると続く、始めていない物は次に始まる、だけを出す", () => {
    expect(work({ state: "asking", lap: 2, slices }).foot).toEqual([{ kind: "answer" }]);
    expect(work({ state: "waiting", step: "design", started: false }).foot).toEqual([{ kind: "next" }]);
  });

  it("再スケジュールの時刻を添える", () => {
    expect(work({ state: "rescheduled", wakeAt: Date.parse("2026-12-22T05:00:00Z") }).wake).toBe("14:00");
    expect(work({}).wake).toBeNull();
  });
});

describe("カードの中身", () => {
  it("人の要求かどうかと概要と開く先を持つ", () => {
    const card = work({ human: true });
    expect(card).toMatchObject({ human: true, summary: seed.summary, href: `#loop=${scene1.key}&item=a`, mine: false });
    expect(card.key).toBe(itemKey({ loop: scene1.key, lane: "a" }));
  });

  it("マージ待ちは PR の様子・先の番号・PR を持ち、完了の画面へ移る。PR の無い値でも描ける", () => {
    const base = themeOf(scene1, "awaiting_merge");
    const prs = base.prs.map((pr) => ({ ...pr, after: [248, 249] }));
    const found = column(view(holding({ ...base, prs }, { ...base, lane: "z", prs: [] })), "merge");
    const [full, bare] = found?.cards ?? [];
    expect(full).toMatchObject({
      kind: "merge",
      href: `#loop=${scene1.key}&view=done&item=${encodeURIComponent(base.lane)}`,
      prs: [{ repo: null, number: 226 }],
      after: [248, 249],
      state: "draft",
    });
    expect(bare).toMatchObject({ prs: [], after: [], state: "waiting" });
  });

  it("GitHub の様子を、マージ待ちのカードに重ねる", () => {
    const base = themeOf(scene1, "awaiting_merge");
    const key = itemKey({ loop: scene1.key, lane: base.lane });
    const pulls = new Map([[key, [pullWith({ number: 226, conflict: "found" })]]]);
    const loop = holding(base);
    const github = { table: pulls, pulls: null, pullsLoad: "ok" } as const;
    const columns = kanbanView([loop], { kind: "loop", key: loop.key }, JST_OFFSET, [], github);
    expect(column(columns, "merge")?.cards[0]).toMatchObject({ state: "conflict" });
  });
});

describe("並びと畳み", () => {
  const lanes = (loops: readonly LoopBoard[], id: ColumnId): readonly string[] =>
    (column(kanbanView(loops, all, JST_OFFSET, [], UNASKED), id)?.cards ?? []).map(laneOf);

  it("対応待ち・実行中・受け付けた・ほかの順で、同じなら古い順", () => {
    const step = { step: "design" } as const;
    const loop = holding(
      theme("other", { ...step, state: "rescheduled", since: 1 }),
      theme("received", { ...step, state: "received", since: 1 }),
      theme("late", { ...step, state: "running", since: 2 }),
      theme("early", { ...step, state: "running", since: 1 }),
      theme("mine", { ...step, state: "escalated", since: 9 }),
    );
    expect(lanes([loop], "design")).toEqual(["mine", "early", "late", "received", "other"]);
  });

  it("マージ待ちはループの並びのまま、その中は順の番号。順の無い物は後ろ", () => {
    const base = themeOf(scene1, "awaiting_merge");
    const at = (lane: string, order: number | null): Theme => ({
      ...base,
      lane,
      prs: order === null ? [] : base.prs.map((pr) => ({ ...pr, order })),
    });
    const unordered = { ...at("a-nil", null), prs: base.prs.map((pr) => ({ ...pr, order: null })) };
    const first = holding(at("a-none", null), unordered, at("a2", 2), at("a1", 1));
    const second = loopWith(holding(at("b1", 1)), { key: "b" });
    expect(lanes([first, second], "merge")).toEqual(["a1", "a2", "a-none", "a-nil", "b1"]);
  });

  const crowded = (n: number, mine = 0): LoopBoard =>
    holding(
      ...Array.from({ length: n }, (_, i) =>
        theme(`x${String(i)}`, { step: "implement", state: i >= n - mine ? "asking" : "waiting" }),
      ),
    );
  const folded = (loop: LoopBoard, unfolded: readonly ColumnId[] = []) => {
    const found = column(view(loop, unfolded), "implement");
    return [found?.cards.length, found?.hidden, found?.count];
  };

  it("9枚以上は8枚と残りの数になり、開くと全部出る", () => {
    expect(folded(crowded(8))).toEqual([8, 0, 8]);
    expect(folded(crowded(11))).toEqual([8, 3, 11]);
    expect(folded(crowded(11), ["implement"])).toEqual([11, 0, 11]);
  });

  it("対応待ちが8件より多ければ、番は全部出す", () => {
    expect(folded(crowded(11, 10))).toEqual([10, 1, 11]);
  });
});

describe("リポジトリとループの名", () => {
  const scene = boardOf("scene2");
  const placesOf = (loops: readonly LoopBoard[], scope: Scope) =>
    cards(kanbanView(loops, scope, JST_OFFSET, [], UNASKED)).map((c) => c.place);
  const places = (scope: Scope) => placesOf(loopsIn(scene, scope), scope);

  it("範囲に2つ以上ある物の名だけを出す", () => {
    for (const place of places(all)) {
      expect(place.repo).not.toBeNull();
      expect(place.loop).not.toBeNull();
    }
    for (const place of placesOf([scene1, loopWith(scene1, { key: "b", name: "別のループ" })], all)) {
      expect(place).toMatchObject({ repo: null, loop: { kind: "named" } });
    }
  });

  it("範囲にループが1つなら、どの選び方でも名を出さない", () => {
    const one = { repo: null, loop: null };
    for (const place of [...places({ kind: "loop", key: "3f9a0c1be27d" }), ...placesOf([scene1], all)]) {
      expect(place).toEqual(one);
    }
  });
});

describe("受け付け中のカード", () => {
  const intake = loopOf("scene7");

  it("受け付けのステップが動いている間は、ループごとに1枚。件数に数えない", () => {
    const columns = view(intake);
    expect(column(columns, "intake")).toMatchObject({
      count: 0,
      hidden: 0,
      cards: [{ kind: "intake", key: intake.key, place: { repo: null, loop: null } }],
    });
    const two = kanbanView([intake, loopWith(intake, { key: "b" })], all, JST_OFFSET, [], UNASKED);
    expect(column(two, "intake")?.cards).toHaveLength(2);
  });

  it("受け付けが動いていなければ出さない", () => {
    expect(cards(view(runnerWith(intake, { state: "down" })))).toEqual([]);
  });
});

describe("畳んだ一覧", () => {
  it("閉じたテーマは列に入れない", () => {
    expect(cards(view(holding(theme("a", { state: "abandoned", prs: [] }))))).toEqual([]);
  });

  it("範囲のループの見送りをまとめ、受け付け中のループの分は出さない", () => {
    const loop = loopOf("scene6");
    const other = loopWith(loop, { key: "b" });
    const intake = loopWith(loop, { key: "c", round: { ...loop.round, phase: "intake" } });
    const { deferred } = foldsView([loop, other, intake]);
    expect(deferred).toHaveLength(4);
    expect(new Set(deferred.map((d) => d.key)).size).toBe(4);
  });
});

describe("マージできる数", () => {
  const base = themeOf(scene1, "awaiting_merge");
  const many = Array.from({ length: 11 }, (_, i): Theme => ({ ...base, lane: `m${String(i)}` }));
  const table = new Map(
    many.map((one, i) => [
      itemKey({ loop: scene1.key, lane: one.lane }),
      [pullWith({ number: 226, approve: null, blocked: i < 2 ? "refused" : "" })],
    ]),
  );
  const readyAt = (pullsLoad: "ok" | "loading" | "failed") => {
    const loop = holding(...many);
    const github = { table, pulls: null, pullsLoad };
    return kanbanView([loop], { kind: "loop", key: loop.key }, JST_OFFSET, [], github);
  };

  it("畳んで隠れたカードも数え、ほかの列は持たない", () => {
    const columns = readyAt("ok");
    const merge = column(columns, "merge");
    expect([merge?.cards.length, merge?.hidden]).toEqual([8, 3]);
    expect(merge?.ready).toBe(merge === undefined ? null : many.length);
    expect(columns.filter((c) => c.id !== "merge").map((c) => c.ready)).toEqual([null, null, null, null]);
  });

  it("聞けていて、マージできる物が無ければ 0", () => {
    const github = { table: new Map(), pulls: null, pullsLoad: "ok" } as const;
    expect(column(kanbanView([holding(...many)], all, JST_OFFSET, [], github), "merge")?.ready).toBe(0);
  });

  it("聞けていない間は数を持たない", () => {
    expect(column(readyAt("loading"), "merge")?.ready).toBeNull();
    expect(column(readyAt("failed"), "merge")?.ready).toBeNull();
  });
});

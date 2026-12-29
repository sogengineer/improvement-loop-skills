import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import type { Board, ChangeResult, MergeBatch, MergeResult, Pulls } from "@/contract/loop-board.types";
import type { Change } from "@/domain/changes";
import type { ConflictsFetch } from "@/domain/poll-plan";
import { pullTable } from "@/domain/pulls";
import type { Item, Route } from "@/domain/route";
import { type SolveView, solveView } from "@/domain/views/solve.view";
import { conflictsOf, NOW } from "../support/boards";
import {
  fakeAnswerSink,
  fakeChangeSink,
  fakeClock,
  fakeLanguage,
  fakeLocation,
  fakeNotifier,
  fakePrefs,
  fakeSource,
  fakeSteerSink,
  fakeTalkSink,
} from "../support/fakes";
import { boardHolding, conflicted, itemOf, pullsWith, theme, waiting } from "../support/solve";

const item = itemOf();
const other = itemOf(waiting("b", 2));
const restart = { kind: "restart" } as const;
const board: Board = boardHolding({}, theme, waiting("b", 2));
const done = (held: Item | null): Route => ({ scope: { kind: "all" }, item: held, view: "done" });

const run = (state: ScreenState, ...actions: readonly ScreenAction[]): ScreenState =>
  actions.reduce(screenReducer, state);
const opened = run(initialState(done(item), "unsupported", true), {
  type: "polled",
  outcome: { fetched: { kind: "ok", board }, detail: null },
  at: NOW,
});
const solving = run(opened, { type: "solveOpened", item });
const read = (held: Item, fetched: ConflictsFetch): ScreenAction => ({ type: "conflictsRead", item: held, fetched });
const ok: ConflictsFetch = { kind: "ok", conflicts: conflictsOf() };
const running: Board = boardHolding({ state: "working", canResume: false }, theme, waiting("b", 2));
const halted: Board = boardHolding({ state: "halted", canResume: true }, theme, waiting("b", 2));
const trusted = (resumes: boolean): ScreenAction => ({ type: "trusted", resumes });
const arrived = (next: Board): ScreenAction => ({
  type: "polled",
  outcome: { fetched: { kind: "ok", board: next }, detail: null },
  at: NOW,
});
const viewIn = ({ board: held, solving: window_, pulls, sending }: ScreenState): SolveView | null =>
  held === null
    ? null
    : solveView(held, window_, {
        table: pullTable(pulls, null),
        sending,
        answering: true,
        scope: { kind: "all" },
        now: NOW,
        offset: 540,
      });
const failureOf = (state: ScreenState): string | null | undefined => viewIn(state)?.failed;

type TrustEvent =
  | { readonly kind: "trust" | "outside" }
  | { readonly kind: "board"; readonly stopped: boolean }
  | { readonly kind: "reply"; readonly ok: boolean };
/** 新設: asked は止まった板で任せたと言ってよい間、sentHere はこの窓から再開を送ったか（流用しない） */
type Trusting = { readonly state: ScreenState; readonly asked: boolean; readonly sentHere: boolean };
const restartSent: ScreenAction = { type: "sent", loop: item.loop, request: restart };

/** 窓のボタンが出ているときだけ押す */
function pressTrust(world: Trusting): Trusting {
  const view = viewIn(world.state);
  if (view?.main !== "trust" || view.sending) {
    return world;
  }
  const state = run(world.state, trusted(view.plan === "resume"));
  return view.plan === "resume" ? { state: run(state, restartSent), asked: true, sentHere: true } : { ...world, state };
}

function trustStep(world: Trusting, event: TrustEvent): Trusting {
  switch (event.kind) {
    case "trust":
      return pressTrust(world);
    case "outside":
      return { ...world, state: run(world.state, restartSent) };
    case "board": {
      const state = run(world.state, arrived(event.stopped ? halted : running));
      return { ...world, state, asked: world.asked && event.stopped };
    }
    case "reply": {
      const result = event.ok ? "recorded" : "failed";
      const state = run(world.state, { type: "replied", loop: item.loop, request: restart, result });
      return { ...world, state, asked: world.asked && event.ok };
    }
  }
}

describe("解消の窓の状態", () => {
  it("開くと調べている形で、閉じると無くなる", () => {
    expect(solving.solving).toEqual({ item, trust: "none", conflicts: { load: "reading" } });
    expect(run(solving, { type: "solveClosed" }).solving).toBeNull();
  });

  it("開いている要求の返りだけを入れ、読めなければ失敗にする", () => {
    expect(run(solving, read(item, ok)).solving?.conflicts).toEqual({ load: "ok", data: conflictsOf() });
    for (const kind of ["failed", "badShape", "newerSchema"] as const) {
      expect(run(solving, read(item, { kind })).solving?.conflicts).toEqual({ load: "failed" });
    }
    expect(run(solving, read(other, ok))).toEqual(solving);
    expect(run(opened, read(item, ok)).solving).toBeNull();
  });

  it("任せると、再開を送るかで様子が分かれ、窓が無ければ何も起きない", () => {
    expect(run(solving, trusted(true)).solving?.trust).toBe("resumed");
    expect(run(solving, trusted(false)).solving?.trust).toBe("waiting");
    expect(run(opened, trusted(true)).solving).toBeNull();
  });

  it("窓から送った再開が通らないときだけ、失敗にする", () => {
    const asked = run(solving, trusted(true));
    const replied = (loop: string, result: "recorded" | "failed", from = asked): string | undefined =>
      run(from, { type: "replied", loop, request: restart, result }).solving?.trust;
    expect(replied(item.loop, "failed")).toBe("failed");
    expect(replied(item.loop, "recorded")).toBe("resumed");
    expect(replied("other", "failed")).toBe("resumed");
    expect(replied(item.loop, "failed", solving)).toBe("none");
    expect(replied(item.loop, "failed", run(solving, trusted(false)))).toBe("waiting");
    const halt = { kind: "instruct", instruction: "halt", lane: "" } as const;
    expect(run(asked, { type: "replied", loop: item.loop, request: halt, result: "failed" }).solving?.trust).toBe(
      "resumed",
    );
    expect(run(opened, { type: "replied", loop: item.loop, request: restart, result: "failed" }).solving).toBeNull();
  });

  it("板が届くと、動いたのを見た後で止まれば、任せる前に戻る", () => {
    const after = run(solving, trusted(true), arrived(running));
    expect(after.solving?.trust).toBe("waiting");
    expect(run(after, arrived(halted)).solving?.trust).toBe("none");
  });

  it("前に押した再開の失敗は窓に出ず、窓から送って通らなければ出て、もう一度任せると消える", () => {
    const send: ScreenAction = { type: "sent", loop: item.loop, request: restart };
    const lost: ScreenAction = { type: "replied", loop: item.loop, request: restart, result: "not_started" };
    const stale = run(opened, arrived(halted), send, lost, { type: "solveOpened", item });
    expect(failureOf(stale)).toBeNull();
    const failed = run(stale, trusted(true), send, lost);
    expect(failureOf(failed)).toBe("not_started");
    expect(failureOf(run(failed, trusted(true), send))).toBeNull();
  });

  it("止まっている板で任せたと言うのは、この窓から再開を送り、まだ動きも失敗も見ていないときだけ", () => {
    const event: fc.Arbitrary<TrustEvent> = fc.oneof(
      fc.record({ kind: fc.constantFrom("trust" as const, "outside" as const) }),
      fc.record({ kind: fc.constant("board" as const), stopped: fc.boolean() }),
      fc.record({ kind: fc.constant("reply" as const), ok: fc.boolean() }),
    );
    fc.assert(
      fc.property(fc.boolean(), fc.array(event, { maxLength: 14 }), (startStopped, events) => {
        const first = run(opened, arrived(startStopped ? halted : running), { type: "solveOpened", item });
        let world: Trusting = { state: first, asked: false, sentHere: false };
        for (const next of events) {
          world = trustStep(world, next);
          const view = viewIn(world.state);
          expect(world.state.board === halted && view?.handed === true && !world.asked).toBe(false);
          expect(view?.failed != null && !world.sentHere).toBe(false);
        }
      }),
      { numRuns: 500 },
    );
  });

  it("別の要求か別の画面へ移ると閉じ、同じ要求の読み直しでは閉じない", () => {
    const moved = (route: Route): ScreenState["solving"] => run(solving, { type: "routeChanged", route }).solving;
    expect(moved(done(item))).not.toBeNull();
    expect(moved(done(other))).toBeNull();
    expect(moved({ scope: { kind: "all" }, item })).toBeNull();
    expect(moved(done(null))).toBeNull();
  });
});

const batchOf = (over: Partial<MergeBatch> = {}): MergeBatch => ({
  id: 5,
  phase: "confirming",
  items: [{ loop: item.loop, lane: item.lane, result: "" }],
  endedAt: null,
  ...over,
});
const ended = (result: MergeResult, over: Partial<MergeBatch> = {}): MergeBatch =>
  batchOf({ phase: "done", endedAt: NOW, items: [{ loop: item.loop, lane: item.lane, result }], ...over });
const pulled = (merging: MergeBatch | null): ScreenAction => ({
  type: "pulled",
  fetched: { kind: "ok", pulls: pullsWith([conflicted()], { merging }) satisfies Pulls },
});
const merge = (...items: readonly Item[]): Change => ({
  kind: "merge",
  targets: items.map((held) => ({ item: held, pulls: [] })),
});
const send = (change: Change = merge(item)): ScreenAction => ({ type: "changeSent", change });
const answered = (result: ChangeResult, change: Change = merge(item)): ScreenAction => ({
  type: "changeReplied",
  change,
  result,
});
const started = (change?: Change): ScreenAction => answered("started", change);
const watching = run(opened, send(), started(), pulled(batchOf()));

type MergeEvent =
  | { readonly kind: "send"; readonly accept: boolean }
  | { readonly kind: "reply" }
  | { readonly kind: "list"; readonly arrives: boolean }
  | { readonly kind: "end"; readonly result: MergeResult };
/** 新設: 配る側の替え玉。組は1つだけで番号は増えるだけ、ours はこの画面が始めた組（流用しない） */
type Merging = {
  readonly state: ScreenState;
  readonly server: MergeBatch;
  readonly reply: ChangeResult | null;
  readonly ours: readonly number[];
};

function sendMerge(world: Merging, accept: boolean): Merging {
  if (world.reply !== null) {
    return world;
  }
  const starts = accept && world.server.endedAt !== null;
  const server = starts ? batchOf({ id: world.server.id + 1 }) : world.server;
  const ours = starts ? [...world.ours, server.id] : world.ours;
  return { state: run(world.state, send()), server, ours, reply: starts ? "started" : "busy" };
}

function mergeStep(world: Merging, event: MergeEvent): Merging {
  const lost: ScreenAction = { type: "pulled", fetched: { kind: "failed" } };
  switch (event.kind) {
    case "send":
      return sendMerge(world, event.accept);
    case "reply":
      return world.reply === null ? world : { ...world, state: run(world.state, answered(world.reply)), reply: null };
    case "list":
      return { ...world, state: run(world.state, event.arrives ? pulled(world.server) : lost) };
    case "end": {
      const { endedAt, id } = world.server;
      return endedAt === null ? { ...world, server: ended(event.result, { id }) } : world;
    }
  }
}

describe("1本だけのマージがコンフリクトで終わったら、自分から開く", () => {
  it("送る前の組の番号と要求を覚え、コンフリクトで終われば開いて、覚えを外す", () => {
    expect(watching.watching).toEqual({ before: null, item });
    const after = run(watching, pulled(ended("conflict")));
    expect(after.solving).toEqual({ item, trust: "none", conflicts: { load: "reading" } });
    expect(after.watching).toBeNull();
    expect(run(after, { type: "solveClosed" }, pulled(ended("conflict"))).solving).toBeNull();
  });

  it("返りの前に組が終わっていても開かず、返りが届いたら開く", () => {
    const early = run(opened, send(), pulled(ended("conflict")));
    expect(early.solving).toBeNull();
    expect(run(early, started()).solving).not.toBeNull();
  });

  it("前の組が残ったまま送り、読み直しが届かなくても開かず、次の組がコンフリクトで終われば開く", () => {
    const sent_ = run(opened, pulled(ended("conflict")), send(), started());
    expect(sent_.watching).toEqual({ before: 5, item });
    expect(sent_.solving).toBeNull();
    const running_ = run(sent_, pulled(batchOf({ id: 6 })));
    expect([running_.solving, running_.watching]).toEqual([null, { before: 5, item }]);
    expect(run(running_, pulled(ended("conflict", { id: 6 }))).solving).not.toBeNull();
    const merged_ = run(running_, pulled(ended("merged", { id: 6 })));
    expect([merged_.solving, merged_.watching]).toEqual([null, null]);
  });

  it("始まらない返りは覚えを外し、マージでない操作は覚えを変えない", () => {
    expect(run(opened, send(), answered("busy")).watching).toBeNull();
    const kept = { before: null, item };
    const others: readonly Change[] = [
      { kind: "act", item, act: "approve", pulls: [] },
      { kind: "mode", repo: "example/ouchi-app", approve: "optional" },
    ];
    for (const change of others) {
      expect(run(watching, send(change)).watching).toEqual(kept);
      expect(run(watching, send(change), answered("busy", change)).watching).toEqual(kept);
      expect(run(watching, send(change), answered("recorded", change)).watching).toEqual(kept);
    }
  });

  it("窓が自分から開くのは、この画面が始めた組がコンフリクトで終わった一覧が届いた後の1回だけ", () => {
    const event: fc.Arbitrary<MergeEvent> = fc.oneof(
      fc.record({ kind: fc.constant("send" as const), accept: fc.boolean() }),
      fc.record({ kind: fc.constant("reply" as const) }),
      fc.record({ kind: fc.constant("list" as const), arrives: fc.boolean() }),
      fc.record({
        kind: fc.constant("end" as const),
        result: fc.constantFrom<MergeResult>("conflict", "merged", "failed", "checks"),
      }),
    );
    const previous = ended("conflict", { id: 1 });
    fc.assert(
      fc.property(fc.array(event, { maxLength: 16 }), (events) => {
        let world: Merging = { state: run(opened, pulled(previous)), server: previous, reply: null, ours: [] };
        const opens: number[] = [];
        for (const next of events) {
          world = mergeStep(world, next);
          if (world.state.solving !== null) {
            const shown = world.state.pulls?.merging;
            const id = shown?.id ?? 0;
            expect([world.ours.includes(id), shown?.items[0]?.result]).toEqual([true, "conflict"]);
            expect(opens).not.toContain(id);
            opens.push(id);
            world = { ...world, state: run(world.state, { type: "solveClosed" }) };
          }
        }
      }),
      { numRuns: 1000 },
    );
  });

  it("終わるまでは覚えたまま。一覧が無い回も残す", () => {
    expect(run(watching, pulled(batchOf())).watching).not.toBeNull();
    expect(run(watching, pulled(null)).watching).not.toBeNull();
    expect(run(watching, { type: "pulled", fetched: { kind: "badShape" } }).watching).not.toBeNull();
  });

  it("結果がコンフリクトでない・別の要求の組に替わった・別の画面では、開かずに覚えを外す", () => {
    const theirs = [{ loop: other.loop, lane: other.lane, result: "conflict" as const }];
    const two = [...ended("conflict").items, ...theirs];
    const replaced = [theirs, two, []].map((items) => pulled(ended("conflict", { id: 6, items })));
    for (const action of [pulled(ended("merged")), ...replaced]) {
      const after = run(watching, action);
      expect([after.solving, after.watching]).toEqual([null, null]);
    }
    const away = run(watching, { type: "routeChanged", route: done(other) }, pulled(ended("conflict")));
    expect([away.solving, away.watching]).toEqual([null, null]);
    const progress = run(
      watching,
      { type: "routeChanged", route: { scope: { kind: "all" }, item } },
      pulled(ended("conflict")),
    );
    expect(progress.solving).toBeNull();
    const none = run(watching, { type: "routeChanged", route: done(null) }, pulled(ended("conflict")));
    expect([none.solving, none.watching]).toEqual([null, null]);
  });

  it("読み込み直した画面と、2本以上か0本のマージでは覚えない", () => {
    expect(run(opened, pulled(ended("conflict"))).solving).toBeNull();
    expect(run(opened, send(merge(item, other)), started(merge(item, other))).watching).toBeNull();
    expect(run(opened, send(merge()), started(merge())).watching).toBeNull();
    expect(run(watching, send(merge(item, other))).watching).toBeNull();
  });
});

describe("ぶつかった所を読む手順", () => {
  function session(conflicts: () => Promise<ConflictsFetch>) {
    const source = { ...fakeSource([{ kind: "ok", board }]), fetchConflicts: conflicts };
    return boardSession({
      source,
      clock: fakeClock(NOW),
      prefs: fakePrefs(),
      notifier: fakeNotifier(),
      urlHash: fakeLocation("#view=done"),
      answers: fakeAnswerSink(),
      changes: fakeChangeSink(),
      steers: fakeSteerSink(),
      talks: fakeTalkSink(),
      language: fakeLanguage(),
    });
  }
  const readWith = async (conflicts: () => Promise<ConflictsFetch>): Promise<ScreenAction[]> => {
    const actions: ScreenAction[] = [];
    session(conflicts).readConflicts((action) => actions.push(action), item);
    await new Promise((resolve) => setTimeout(resolve, 0));
    return actions;
  };

  it("返りを要求と一緒に知らせ、口が投げても読めなかったと知らせる", async () => {
    expect(await readWith(() => Promise.resolve(ok))).toEqual([read(item, ok)]);
    expect(await readWith(() => Promise.reject(new Error("x")))).toEqual([read(item, { kind: "failed" })]);
  });
});

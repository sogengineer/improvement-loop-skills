import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { Board, LoopBoard, Pull, ThemeConflicts } from "@/contract/loop-board.types";
import { pullTable } from "@/domain/pulls";
import { formatRoute } from "@/domain/route";
import { NOTHING_SENT, replied, type SendingState, sent } from "@/domain/sending";
import type { Solving, Trust } from "@/domain/solve";
import { type SolveLook, type SolveView, showsSpots, solveView, warnsReapprove } from "@/domain/views/solve.view";
import { boardWith, conflictsOf, NOW, spotWith, unreadableOf } from "../support/boards";
import {
  boardHolding,
  conflicted,
  itemOf,
  loopHolding,
  pullsWith,
  theme,
  turnWith,
  urlOf,
  waiting,
} from "../support/solve";

const restart = { kind: "restart" } as const;
const item = itemOf();
const solvingWith = (data: ThemeConflicts | "reading" | "failed", trust: Trust = "none"): Solving => ({
  item,
  trust,
  conflicts: typeof data === "string" ? { load: data } : { load: "ok", data },
});
const lookWith = (pulls: readonly Pull[], over: Partial<SolveLook> = {}): SolveLook => ({
  table: pullTable(pullsWith(pulls.map((pull) => ({ ...pull, loop: item.loop, lane: item.lane }))), null),
  sending: NOTHING_SENT,
  answering: true,
  scope: { kind: "all" },
  now: NOW,
  offset: 540,
  ...over,
});

type Given = {
  readonly runner?: Partial<LoopBoard["runner"]>;
  readonly board?: Board;
  readonly pulls?: readonly Pull[];
  readonly solving?: Solving;
  readonly look?: Partial<SolveLook>;
};

function viewOf({ runner = {}, board, pulls = [conflicted()], solving, look = {} }: Given = {}): SolveView {
  const found = solveView(board ?? boardHolding(runner), solving ?? solvingWith(conflictsOf()), lookWith(pulls, look));
  if (found === null) {
    throw new Error("窓が無い");
  }
  return found;
}

const names = (paths: readonly string[]): readonly string[] => {
  const data = conflictsOf([{ files: paths.map((path) => spotWith(path)) }]);
  const { spots } = viewOf({ solving: solvingWith(data) });
  return spots.load === "ok" ? spots.groups.flatMap((group) => group.files.map((file) => file.name)) : [];
};

const sending = (loop = item.loop): SendingState => sent(NOTHING_SENT, loop, restart);

describe("解消の窓の見せる形", () => {
  it("開いていなければ無い", () => {
    expect(solveView(boardHolding(), null, lookWith([]))).toBeNull();
  });

  it("ファイルはフォルダを付けず、重なるときだけ上のフォルダを1つ足し、それでも重なれば全部出す", () => {
    expect(names(["apps/web/src/SaveBar.tsx", "apps/api/src/b.ts"])).toEqual(["SaveBar.tsx", "b.ts"]);
    expect(names(["apps/web/index.ts", "apps/api/index.ts"])).toEqual(["web/index.ts", "api/index.ts"]);
    expect(names(["apps/web/src/index.ts", "apps/api/src/index.ts"])).toEqual([
      "apps/web/src/index.ts",
      "apps/api/src/index.ts",
    ]);
    expect(names(["index.ts", "src/index.ts"])).toEqual(["index.ts", "src/index.ts"]);
  });

  it("カードの鍵は PR の番号とパスで、組の名は2つ以上のときだけ付け、残りと文書は全部の PR の合計", () => {
    const data = conflictsOf([
      { number: 1, files: [spotWith("a.ts")], more: 2, documents: 1 },
      { number: 2, files: [spotWith("a.ts")], more: 1, documents: 1 },
      { number: 3, files: [] },
    ]);
    const pulls = [conflicted(1), conflicted(2, { repo: "example/ouchi-web" })];
    const board = boardHolding({}, waiting("a", 1, 2));
    const { spots } = viewOf({ board, pulls, solving: solvingWith(data) });
    expect(spots).toMatchObject({
      load: "ok",
      more: 3,
      documents: 2,
      groups: [
        { repo: "ouchi-app", number: 1, files: [{ key: '[1,"a.ts"]' }] },
        { repo: "ouchi-web", number: 2, files: [{ key: '[2,"a.ts"]' }] },
      ],
    });
    const one = viewOf().spots;
    expect(one.load === "ok" ? one.groups.map((group) => group.repo) : []).toEqual([null]);
  });

  it("文書だけのコンフリクトも、調べられた形にする", () => {
    const data = conflictsOf([{ files: [], documents: 2 }]);
    expect(viewOf({ solving: solvingWith(data) }).spots).toEqual({ load: "ok", groups: [], more: 0, documents: 2 });
  });

  const lost: readonly (readonly [string, Solving])[] = [
    ["読みの失敗", solvingWith("failed")],
    ["GitHub に聞けない", solvingWith(conflictsOf([{}], { known: false }))],
    ["PR を調べられない", solvingWith(conflictsOf([{}, { number: 2, known: false, files: [] }]))],
    ["ファイルも文書も0件", solvingWith(conflictsOf([]))],
  ];
  for (const [name, solving] of lost) {
    it(`${name}は、調べられないにする`, () => {
      expect(viewOf({ solving }).spots).toEqual({ load: "failed" });
    });
  }

  it("調べている間は、調べている", () => {
    expect(viewOf({ solving: solvingWith("reading") }).spots).toEqual({ load: "reading" });
  });

  it("始まらない知らせは、一番新しい時刻から10分を過ぎたときだけ、まだ始まらない形で出す", () => {
    const late = (...moved: readonly (number | null)[]): number | null => {
      const data = conflictsOf(moved.map((movedAt, i) => ({ number: i + 1, movedAt })));
      return viewOf({ solving: solvingWith(data) }).late;
    };
    expect(late(NOW - 600_000)).toBeNull();
    expect(late(NOW - 601_000)).toBe(10);
    expect(late(NOW - 1_500_000, NOW - 660_000)).toBe(11);
    expect(late(null)).toBeNull();
    expect(viewOf({ solving: solvingWith("reading") }).late).toBeNull();
    const old = solvingWith(conflictsOf([{ movedAt: NOW - 3_000_000 }]));
    expect(viewOf({ solving: old, runner: { canResume: true } }).late).toBeNull();
  });

  it("上限の時刻は日時にし、無ければ null", () => {
    expect(viewOf({ runner: { state: "limited", resumeAt: NOW } }).until).toMatchObject({ kind: "today" });
    expect(viewOf({ runner: { state: "limited", resumeAt: null } }).until).toBeNull();
    expect(viewOf().until).toBeNull();
  });

  it("無くなった後にできることは、そのままマージか Approve のし直し", () => {
    const canDo = (over: Parameters<typeof conflicted>[1]): SolveView["after"] =>
      viewOf({ pulls: [conflicted(1, { conflict: "none", blocked: "", ...over })] }).after;
    expect(canDo({})).toBe("ready");
    expect(canDo({ blocked: "unapproved", approve: { needed: true, state: "changed", at: null } })).toBe("unapproved");
    expect(canDo({ blocked: "checks", checks: "failed" })).toBeNull();
    expect(viewOf().after).toBeNull();
  });

  it("取り込み先はコンフリクトのある PR の物で、無ければ最初の PR、分からなければ main", () => {
    const two = boardHolding({}, waiting("a", 1, 2));
    const pulls = [conflicted(1, { conflict: "none", base: "x" }), conflicted(2, { base: "develop" })];
    expect(viewOf({ board: two, pulls }).base).toBe("develop");
    expect(viewOf({ pulls: [conflicted(1, { conflict: "unknown", base: "release" })] }).base).toBe("release");
    expect(viewOf({ pulls: [] }).base).toBe("main");
  });

  it("Approve が要って効いている PR があるときだけ、もう一度要ると知らせる", () => {
    const approval = (needed: boolean, state: "approved" | "none"): boolean =>
      viewOf({ pulls: [conflicted(1, { approve: { needed, state, at: null } })] }).reapprove;
    expect(approval(true, "approved")).toBe(true);
    expect(approval(true, "none")).toBe(false);
    expect(approval(false, "approved")).toBe(false);
    expect(viewOf({ pulls: [conflicted(1, { approve: null })] }).reapprove).toBe(false);
  });

  it("GitHub の行き先は、コンフリクトのある PR の /conflicts で、2本以上のときだけリポジトリを付ける", () => {
    expect(viewOf().github).toEqual([{ repo: null, number: 1, href: `${urlOf(1)}/conflicts` }]);
    const two = boardHolding({}, waiting("a", 1, 2));
    const found = [conflicted(1), conflicted(2)];
    expect(viewOf({ board: two, pulls: found }).github.map((link) => link.repo)).toEqual(["ouchi-app", "ouchi-app"]);
  });

  it("様子が分からないときは、記録の番号のある PR を全部出し、URL の無い物は出さない", () => {
    const two = boardHolding({}, waiting("a", 1, 2));
    expect(viewOf({ board: two, pulls: [] }).github.map((link) => link.number)).toEqual([1, 2]);
    const unlinked = boardHolding({}, { ...theme, prs: theme.prs.map((pr) => ({ ...pr, url: null })) });
    expect(viewOf({ board: unlinked, pulls: [] }).github).toEqual([]);
    expect(viewOf({ pulls: [conflicted(1, { url: null })] }).github).toEqual([]);
  });

  it("読めないループでは、GitHub の様子の PR を行き先にする", () => {
    const board = boardWith(unreadableOf(loopHolding().key));
    const view = viewOf({ board });
    expect(view).toMatchObject({ plan: "unreadable", main: "github", after: null });
    expect(view.github.map((link) => link.number)).toEqual([1]);
  });

  type Row = readonly [string, Given, SolveView["main"]];
  const answered = { turns: [turnWith("merge")] };
  const rows: readonly Row[] = [
    ["ほかは任せる", {}, "trust"],
    ["再開は任せる", { runner: { canResume: true } }, "trust"],
    ["送れない画面の再開は GitHub", { runner: { canResume: true }, look: { answering: false } }, "github"],
    ["送れない画面でも、ほかは任せる", { look: { answering: false } }, "trust"],
    ["対応待ちは対応する", { board: boardHolding({}, { ...theme, ...answered }) }, "turn"],
    ["終わったループは GitHub", { runner: { state: "finished" } }, "github"],
    ["上限は閉じる", { runner: { state: "limited" } }, "close"],
    ["止めている途中は閉じる", { runner: { state: "stopping" } }, "close"],
    ["解消中は閉じる", { pulls: [conflicted(1, { blocked: "busy" })] }, "close"],
    ["任せた後は閉じる", { solving: solvingWith("reading", "waiting") }, "close"],
    ["無くなったら閉じる", { pulls: [conflicted(1, { conflict: "none", blocked: "" })] }, "close"],
    [
      "再開を送っている間は、任せるのボタンのまま",
      { runner: { canResume: true }, solving: solvingWith("reading", "resumed"), look: { sending: sending() } },
      "trust",
    ],
  ];
  for (const [name, given, expected] of rows) {
    it(`主のボタン: ${name}`, () => {
      expect(viewOf(given).main).toBe(expected);
    });
  }

  it("任せて送るのは、止まったループの再開だけで、ほかの様子では何も送らない", () => {
    expect(viewOf({ runner: { canResume: true } }).restart).toEqual(restart);
    const quiet: readonly Given[] = [
      {},
      { runner: { state: "limited" } },
      { runner: { state: "stopping" } },
      { runner: { state: "finished" } },
      { pulls: [conflicted(1, { blocked: "busy" })] },
      { board: boardHolding({ canResume: true }, { ...theme, ...answered }) },
      { runner: { canResume: true }, pulls: [conflicted(1, { conflict: "none", blocked: "" })] },
    ];
    expect(quiet.map((given) => viewOf(given).restart)).toEqual(quiet.map(() => null));
  });

  it("送っている間は、再開を送った窓のループの再開だけを見て、ほかの様子では見ない", () => {
    const asked = solvingWith("reading", "resumed");
    expect(viewOf({ solving: asked, look: { sending: sending() } }).sending).toBe(true);
    expect(viewOf({ solving: asked, look: { sending: sending("other") } }).sending).toBe(false);
    for (const trust of ["none", "waiting", "failed"] as const) {
      expect(viewOf({ solving: solvingWith("reading", trust), look: { sending: sending() } }).sending).toBe(false);
    }
  });

  it("再開が通らなかった理由は、この窓から送って通らなかったときだけ出す", () => {
    const look = { sending: replied(sending(), item.loop, restart, "not_started") };
    const failedAt = (trust: Trust): SolveView["failed"] =>
      viewOf({ solving: solvingWith("reading", trust), look }).failed;
    expect(failedAt("failed")).toBe("not_started");
    expect([failedAt("none"), failedAt("waiting"), failedAt("resumed")]).toEqual([null, null, null]);
    expect(viewOf({ solving: solvingWith("reading", "failed") }).failed).toBeNull();
  });

  it("任せた形は、任せた後で、ループが解消する様子で、送っている間でないときだけ", () => {
    const handedAt = (runner: Partial<LoopBoard["runner"]>, trust: Trust, look: Partial<SolveLook> = {}): boolean =>
      viewOf({ runner, solving: solvingWith("reading", trust), look }).handed;
    for (const runner of [{}, { canResume: true }, { state: "limited" as const }]) {
      expect([handedAt(runner, "waiting"), handedAt(runner, "resumed")]).toEqual([true, true]);
      expect([handedAt(runner, "none"), handedAt(runner, "failed")]).toEqual([false, false]);
    }
    for (const runner of [{ state: "stopping" as const }, { state: "finished" as const }]) {
      expect(handedAt(runner, "waiting")).toBe(false);
    }
    expect(handedAt({ canResume: true }, "resumed", { sending: sending() })).toBe(false);
    const busy = [conflicted(1, { blocked: "busy" })];
    expect(viewOf({ pulls: busy, solving: solvingWith("reading", "waiting") }).handed).toBe(true);
  });

  it("対応する行き先は、要求の引き出し", () => {
    expect(viewOf().turnHref).toBe(formatRoute({ scope: { kind: "all" }, item }));
  });

  it("Approve の知らせと、カードを出す形", () => {
    const view = viewOf();
    const warned = (over: Partial<SolveView>): boolean => warnsReapprove({ ...view, reapprove: true, ...over });
    expect(warned({ main: "trust" })).toBe(true);
    expect(warned({ main: "close", handed: true })).toBe(true);
    expect(warned({ main: "close", plan: "working" })).toBe(true);
    expect(warned({ main: "close", plan: "limited" })).toBe(true);
    expect(warned({ main: "close", plan: "stopping" })).toBe(false);
    expect(warnsReapprove({ ...view, reapprove: false })).toBe(false);
    const shown = (["cleared", "turn", "unreadable", "soon", "finished"] as const).map((plan) =>
      showsSpots({ ...view, plan }),
    );
    expect(shown).toEqual([false, false, false, true, true]);
  });

  it("終わった・読めない・無くなったでは、任せるを主にしない", () => {
    const given = fc.record({
      state: fc.constantFrom<LoopBoard["runner"]["state"]>("finished", "halted", "working"),
      canResume: fc.boolean(),
      conflict: fc.constantFrom<Pull["conflict"]>("none", "found"),
      answering: fc.boolean(),
      trust: fc.constantFrom<Trust>("none", "waiting", "resumed", "failed"),
    });
    fc.assert(
      fc.property(given, ({ state, canResume, conflict, answering, trust }) => {
        const view = viewOf({
          runner: { state, canResume },
          pulls: [conflicted(1, { conflict, blocked: "refused" })],
          solving: solvingWith("reading", trust),
          look: { answering },
        });
        if (view.plan === "finished" || view.plan === "unreadable" || view.plan === "cleared") {
          expect(view.main).not.toBe("trust");
        }
        if (view.plan === "resume" && !answering) {
          expect(view.main).toBe("github");
        }
      }),
    );
  });
});

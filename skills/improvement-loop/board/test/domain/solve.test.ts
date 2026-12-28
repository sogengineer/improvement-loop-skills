import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { LoopBoard, Pull, Theme } from "@/contract/loop-board.types";
import { type SolvePlan, type Solving, solvePlan, type Trust, trustSeen } from "@/domain/solve";
import { boardWith, prWith, unreadableOf } from "../support/boards";
import { boardHolding, conflicted, itemOf, loopHolding, stoppedWith, theme, turnWith } from "../support/solve";

type Runner = Partial<LoopBoard["runner"]>;
type Case = {
  readonly runner?: Runner;
  readonly held?: Theme;
  readonly pulls?: readonly Pull[];
};

const planOf = ({ runner = {}, held = theme, pulls = [conflicted()] }: Case): SolvePlan =>
  solvePlan(boardHolding(runner, held), itemOf(held), pulls);
const recorded = (checks: "passed" | "merging"): Theme => ({
  ...theme,
  prs: theme.prs.map((pr) => ({ ...pr, checks })),
});
const clean = conflicted(1, { conflict: "none", blocked: "" });

describe("任せたら何が起きるか", () => {
  const rows: readonly (readonly [string, Case, SolvePlan["kind"]])[] = [
    ["取り込みの問いがあれば、先に対応する", { held: { ...theme, turns: [turnWith("merge")] } }, "turn"],
    ["取り込みで止まった予期せぬ停止も、先に対応する", { held: { ...theme, turns: [stoppedWith("merge")] } }, "turn"],
    ["テーマをやめる問いは、数えない", { held: { ...theme, turns: [turnWith("theme")] } }, "soon"],
    ["GitHub でコンフリクトなしなら、無くなった", { pulls: [clean] }, "cleared"],
    ["GitHub で終わった PR は、無くなった", { pulls: [conflicted(1, { state: "merged" })] }, "cleared"],
    ["有無を計算中の間は、無くなったと言わない", { pulls: [conflicted(1, { conflict: "unknown" })] }, "soon"],
    ["聞けていない間は、無くなったと言わない", { pulls: [] }, "soon"],
    ["番号のある PR が無ければ、無くなったと言わない", { held: { ...theme, prs: [] }, pulls: [] }, "soon"],
    [
      "聞けていない PR が1本でも残れば、無くなったと言わない",
      { held: { ...theme, prs: [...theme.prs, prWith({ number: 2 })] }, pulls: [clean] },
      "soon",
    ],
    ["再開できるなら再開", { runner: { canResume: true } }, "resume"],
    ["無くなっていれば、再開より先", { runner: { canResume: true }, pulls: [clean] }, "cleared"],
    ["終わったループ", { runner: { state: "finished" } }, "finished"],
    ["止めている途中", { runner: { state: "stopping" } }, "stopping"],
    ["取り込みの印", { pulls: [conflicted(1, { blocked: "busy" })] }, "working"],
    ["記録が取り込み中", { held: recorded("merging") }, "working"],
    ["使用量の上限", { runner: { state: "limited", resumeAt: 5 } }, "limited"],
    ["ほか", {}, "soon"],
  ];
  for (const [name, given, expected] of rows) {
    it(name, () => {
      expect(planOf(given).kind).toBe(expected);
    });
  }

  it("上限の時刻は、ランナーが続ける時刻", () => {
    expect(planOf({ runner: { state: "limited", resumeAt: 5 } })).toEqual({ kind: "limited", until: 5 });
  });

  it("読めないループと、無い要求は、記録を読めない", () => {
    const unreadable = boardWith(unreadableOf(loopHolding().key));
    expect(solvePlan(unreadable, itemOf(), [conflicted()])).toEqual({ kind: "unreadable" });
    expect(solvePlan(boardHolding(), { ...itemOf(), lane: "none" }, [])).toEqual({ kind: "unreadable" });
  });

  it("送るのは再開できるときだけで、無くなったと言うのは全部の PR がコンフリクトなしか終わったときだけ", () => {
    const given = fc.record({
      state: fc.constantFrom<LoopBoard["runner"]["state"]>("finished", "stopping", "halted", "working", "limited"),
      canResume: fc.boolean(),
      conflict: fc.constantFrom<Pull["conflict"]>("none", "found", "unknown"),
      prState: fc.constantFrom<Pull["state"]>("open", "merged", "closed"),
      blocked: fc.constantFrom<Pull["blocked"]>("", "busy", "conflict", "refused"),
      checks: fc.constantFrom<"passed" | "merging">("passed", "merging"),
      asked: fc.boolean(),
    });
    fc.assert(
      fc.property(given, ({ state, canResume, conflict, prState, blocked, checks, asked }) => {
        const pull = conflicted(1, { conflict, state: prState, blocked });
        const turns = asked ? [turnWith("merge")] : [];
        const plan = planOf({ runner: { state, canResume }, held: { ...recorded(checks), turns }, pulls: [pull] });
        expect(plan.kind === "resume" && !canResume).toBe(false);
        if (plan.kind === "cleared") {
          expect(prState !== "open" || conflict === "none").toBe(true);
          expect(asked).toBe(false);
        }
        if (asked) {
          expect(plan.kind).toBe("turn");
        }
      }),
    );
  });
});

describe("板が届いたときの、任せた後の様子", () => {
  const solvingWith = (trust: Trust): Solving => ({ item: itemOf(), trust, conflicts: { load: "reading" } });
  const boards = {
    stopped: boardHolding({ canResume: true }),
    running: boardHolding({ canResume: false }),
    unreadable: boardWith(unreadableOf(loopHolding().key)),
    missing: boardWith(),
  };
  const table: Readonly<Record<Trust, Readonly<Record<keyof typeof boards, Trust>>>> = {
    none: { stopped: "none", running: "none", unreadable: "none", missing: "none" },
    waiting: { stopped: "none", running: "waiting", unreadable: "waiting", missing: "waiting" },
    resumed: { stopped: "resumed", running: "waiting", unreadable: "resumed", missing: "resumed" },
    failed: { stopped: "failed", running: "failed", unreadable: "failed", missing: "failed" },
  };
  for (const trust of ["none", "waiting", "resumed", "failed"] as const) {
    for (const name of ["stopped", "running", "unreadable", "missing"] as const) {
      it(`${trust}で ${name}なら ${table[trust][name]}`, () => {
        const before = solvingWith(trust);
        const after = trustSeen(before, boards[name]);
        expect(after?.trust).toBe(table[trust][name]);
        expect(after === before).toBe(table[trust][name] === trust);
      });
    }
  }

  it("ほかのループが先に並んでいても、窓のループの様子で決める", () => {
    const other = { ...loopHolding({ canResume: false }), key: "other" };
    const after = trustSeen(solvingWith("resumed"), boardWith(other, loopHolding({ canResume: true })));
    expect(after?.trust).toBe("resumed");
  });

  it("窓が無ければ、無いまま", () => {
    expect(trustSeen(null, boards.stopped)).toBeNull();
  });
});

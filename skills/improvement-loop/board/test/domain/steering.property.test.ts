import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { addSteering } from "@/application/use-cases/add-steering.use-case";
import { readOrder } from "@/application/use-cases/poll-board.use-case";
import { FreeText } from "@/contract/free-text";
import type { LoopBoard, SteerResult, Theme } from "@/contract/loop-board.types";
import { formatRoute, type Item, parseRoute, ROUND_LANE, type Route, type Scope } from "@/domain/route";
import {
  type Addition,
  additionOf,
  EMPTY_DRAFT,
  lackOf,
  type SteerDraft,
  steerText,
  targetKey,
} from "@/domain/steering";
import { headView } from "@/domain/views/head.view";
import { kanbanView } from "@/domain/views/kanban.view";
import { navView } from "@/domain/views/nav.view";
import { boardWith, JST_OFFSET, loopOf, loopWith, NOW, UNASKED } from "../support/boards";
import { fakeClock, fakeSource } from "../support/fakes";

const ITEMS: readonly Item[] = [
  { loop: "k", lane: "r1/a" },
  { loop: "k", lane: ROUND_LANE },
  { loop: "l", lane: ROUND_LANE },
  { loop: "k", lane: "r1/b" },
];
const PICK = fc.constantFrom(0, 1, 2, 3);
const itemAt = (n: number): Item => ITEMS[n] ?? { loop: "k", lane: ROUND_LANE };
const keyAt = (n: number): string => targetKey(itemAt(n));
const routeOf = (n: number): Route => ({ scope: { kind: "all" }, view: "steer", item: itemAt(n) });

type Field = keyof SteerDraft;
type Step =
  | { readonly kind: "write"; readonly field: Field }
  | { readonly kind: "switch" | "open"; readonly to: number }
  | { readonly kind: "send" }
  | { readonly kind: "reply"; readonly which: number; readonly result: SteerResult };

/** 新設: 並びの途中の様子。live は本人が書いてまだ届いていない字で、下書きからは作らない（流用しない） */
type World = {
  readonly state: ScreenState;
  readonly at: number;
  readonly written: number;
  readonly live: readonly string[];
  readonly flying: readonly Addition[];
};

const startAt = (at: number): World => ({ state: initialState(routeOf(at)), at, written: 0, live: [], flying: [] });
const TOKENS = /w\d+/g;
const tokensIn = (value: unknown): readonly string[] => JSON.stringify(value ?? null).match(TOKENS) ?? [];
const fieldsAt = (n: number): readonly Field[] =>
  itemAt(n).lane === ROUND_LANE ? ["title", "change", "criteria"] : ["change", "criteria"];
const draftAt = ({ state }: World, n: number): SteerDraft => state.steering.drafts[keyAt(n)] ?? EMPTY_DRAFT;
const isBusy = ({ state, at }: World): boolean => state.steering.adds[keyAt(at)]?.kind === "sending";
const acted = (world: World, ...actions: readonly ScreenAction[]): World => ({
  ...world,
  state: actions.reduce(screenReducer, world.state),
});

function wrote(world: World, field: Field): World {
  const token = `w${String(world.written + 1)}`;
  const draft = draftAt(world, world.at);
  const next = acted(world, { type: "steerDrafted", key: keyAt(world.at), draft: { ...draft, [field]: token } });
  const live = [...world.live.filter((old) => old !== draft[field]), token];
  return { ...next, written: world.written + 1, live: isBusy(world) ? world.live : live };
}

function sent(world: World): World {
  const draft = draftAt(world, world.at);
  if (isBusy(world) || tokensIn(draft).length === 0) {
    return world;
  }
  const addition = additionOf(itemAt(world.at), draft, steerText(draft, "h"));
  return { ...acted(world, { type: "addSent", addition }), flying: [...world.flying, addition] };
}

function replied(world: World, which: number, result: SteerResult): World {
  const addition = world.flying[which];
  if (addition === undefined) {
    return world;
  }
  const reached = result === "recorded" ? tokensIn(addition) : [];
  const next = acted(world, { type: "addReplied", addition, result });
  const flying = world.flying.filter((one) => one !== addition);
  return { ...next, flying, live: world.live.filter((token) => !reached.includes(token)) };
}

function after(world: World, step: Step): World {
  switch (step.kind) {
    case "write":
      return wrote(world, step.field);
    case "switch": {
      const carried: ScreenAction = { type: "steerCarried", from: itemAt(world.at), to: itemAt(step.to) };
      return { ...acted(world, carried, { type: "routeChanged", route: routeOf(step.to) }), at: step.to };
    }
    case "open":
      return { ...acted(world, { type: "routeChanged", route: routeOf(step.to) }), at: step.to };
    case "send":
      return sent(world);
    case "reply":
      return replied(world, step.which, step.result);
  }
}

/** 新設: 並びを全部通す広さ。宛先と返りを増やした組は、手を短くしないと時間に収まらない（流用しない） */
type Reach = { readonly depth: number; readonly items: number; readonly results: readonly SteerResult[] };

const DEEP: Reach = { depth: 6, items: 3, results: ["recorded", "failed"] };
const WIDE: Reach = { depth: 5, items: ITEMS.length, results: ["recorded", "failed", "closed"] };

const stepsFrom = ({ at, flying }: World, { items, results }: Reach): readonly Step[] => [
  ...fieldsAt(at).map((field) => ({ kind: "write", field }) as const),
  ...ITEMS.slice(0, items).map((_, to) => ({ kind: "switch", to }) as const),
  ...ITEMS.slice(0, items).flatMap((_, to) => (to === at ? [] : [{ kind: "open", to } as const])),
  { kind: "send" },
  ...flying.flatMap((_, which) => results.map((result) => ({ kind: "reply", which, result }) as const)),
];

const sorted = (tokens: readonly string[]): string => tokens.toSorted((a, b) => a.localeCompare(b)).join(" ");

function faultOf(world: World): string | null {
  const { drafts, adds } = world.state.steering;
  if (sorted(tokensIn(drafts)) !== sorted(world.live)) {
    return `下書き ${sorted(tokensIn(drafts))}、まだ届いていない字 ${sorted(world.live)}`;
  }
  const hidden = ITEMS.find((_, n) => !fieldsAt(n).includes("title") && draftAt(world, n).title !== "");
  if (hidden !== undefined) {
    return `題の欄が無い ${hidden.lane} の下書きに題がある`;
  }
  const covered = ITEMS.find((_, n) => adds[keyAt(n)]?.kind === "added" && tokensIn(draftAt(world, n)).length > 0);
  return covered === undefined ? null : `${covered.lane} に書きかけがあるのに、届いた様子が残る`;
}

/** 決まった長さまでの操作の並びを全部通す。乱数では、送っている間に宛先を替える並びをほとんど引かない */
function faultsWithin(reach: Reach): { readonly faults: readonly string[]; readonly tried: number } {
  const faults: string[] = [];
  let tried = 0;
  const walk = (world: World, path: readonly Step[]): void => {
    tried += 1;
    const fault = faultOf(world);
    if (fault !== null) {
      faults.push(`${fault}: ${JSON.stringify(path)}`);
      return;
    }
    for (const step of path.length < reach.depth ? stepsFrom(world, reach) : []) {
      const next = after(world, step);
      if (next !== world) {
        walk(next, [...path, step]);
      }
    }
  };
  walk(startAt(0), []);
  walk(startAt(1), []);
  return { faults: faults.slice(0, 3), tried };
}

const LOADED_ENUMERATION_TIMEOUT_MS = 30_000;

describe("追加の指定の性質", () => {
  it.each([
    ["長い並び", DEEP],
    ["進行中の要求が2つあり、断られもする並び", WIDE],
  ])(
    "%sでも、書いた字は届くか本人が書き替えるまで消えず、題は欄のある宛先にだけあり、書きかけに届いた様子は付かない",
    (_, reach) => {
      const { faults, tried } = faultsWithin(reach);
      expect(faults).toEqual([]);
      expect(tried).toBeGreaterThan(100_000);
    },
    LOADED_ENUMERATION_TIMEOUT_MS,
  );

  it("同じ宛先を何回押しても、返りが来るまで口は1回", async () => {
    const presses = fc.array(fc.record({ press: fc.boolean(), at: PICK }), { maxLength: 8 });
    const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
    await fc.assert(
      fc.asyncProperty(presses, async (steps) => {
        const calls: number[] = [];
        const waiting = new Map<number, (result: SteerResult) => void>();
        const expected: number[] = [];
        const inFlight = new Set<string>();
        const deps = {
          source: fakeSource([{ kind: "failed" }]),
          clock: fakeClock(NOW),
          reads: { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() },
          opened: () => null,
        };
        for (const { press, at } of steps) {
          if (press) {
            if (!waiting.has(at)) {
              expected.push(at);
            }
            const sink = {
              add: (): Promise<SteerResult> => {
                calls.push(at);
                return new Promise((resolve) => waiting.set(at, resolve));
              },
            };
            addSteering({ ...deps, sink }, inFlight, () => undefined, { kind: "steer", item: itemAt(at), text: "t" });
          } else {
            waiting.get(at)?.("recorded");
            waiting.delete(at);
          }
          await settle();
        }
        expect(calls).toEqual(expected);
      }),
      { numRuns: 200 },
    );
  });

  const word = fc.string({ unit: "grapheme", minLength: 1, maxLength: 8 });
  const scope: fc.Arbitrary<Scope> = fc.oneof(
    fc.constant({ kind: "all" as const }),
    fc.record({ kind: fc.constant("project" as const), id: word }),
    fc.record({ kind: fc.constant("loop" as const), key: word }),
  );
  const item = fc.option(fc.record({ loop: word, lane: word }), { nil: null });

  it("追加の指定の画面の URL は、読んで書くと元に戻り、at は付かない", () => {
    fc.assert(
      fc.property(scope, item, fc.nat(), (where, chosen, at) => {
        const route: Route = { scope: where, view: "steer", item: chosen };
        const hash = formatRoute({ ...route, at });
        expect(parseRoute(hash)).toEqual(route);
        expect(formatRoute(parseRoute(hash))).toBe(hash);
        expect(hash.includes("at=")).toBe(false);
        expect(parseRoute(`${formatRoute(route)}&at=${String(at)}`)).toEqual(route);
      }),
    );
  });

  const unit = fc.constantFrom("a", "あ", "👨‍👩‍👧", "é", "𠮟", "\n");
  const nearLimit = (limit: number): fc.Arbitrary<string> =>
    fc
      .tuple(fc.integer({ min: limit - 40, max: limit }), fc.array(unit, { maxLength: 30 }))
      .map(([length, units]) => `x${"a".repeat(length)}${units.join("")}x`);
  const points = (text: string): number => [...text].length;

  for (const [field, limit, target] of [
    ["text", 2000, itemAt(0)],
    ["title", 120, itemAt(2)],
  ] as const) {
    it(`字数は符号位置で数え、${field} は通れば${String(limit)}字以内、超えた分を減らすとちょうど通る`, () => {
      const draftOf = (value: string): SteerDraft => ({
        title: field === "title" ? value : "t",
        change: "",
        criteria: "",
      });
      const textOf = (value: string): string => (field === "text" ? value : "");
      fc.assert(
        fc.property(nearLimit(limit), (value) => {
          const lack = lackOf(target, draftOf(value), textOf(value));
          if (lack === null) {
            expect(points(value)).toBeLessThanOrEqual(limit);
            return;
          }
          expect(lack).toEqual({ kind: "long", field, over: points(value) - limit });
          const cut = [...value].slice(0, limit).join("");
          expect(points(cut)).toBe(limit);
          expect(lackOf(target, draftOf(cut), textOf(cut))).toBeNull();
        }),
      );
    });
  }

  const bullet = fc.constantFrom("- ", "* ", "・", " ", "・ ", "-\t");
  const body = fc.constantFrom("条件", "a b", "x-y", "-5度まで", "*強調*");
  const line = fc.oneof(
    fc.tuple(fc.array(bullet, { maxLength: 3 }), body).map(([heads, text]) => ({ raw: heads.join("") + text, text })),
    fc
      .tuple(fc.array(bullet, { maxLength: 4 }), fc.constantFrom("", "-", "*"))
      .map(([heads, last]) => ({ raw: heads.join("") + last, text: "" })),
  );

  it("条件は二重の箇条にならず、空の条件が入らない。条件が無ければ見出しも書かない", () => {
    fc.assert(
      fc.property(fc.array(line, { maxLength: 5 }), fc.constantFrom("", " ", "変化"), (lines, change) => {
        const criteria = lines.map((one) => one.raw).join("\n");
        const out = steerText({ title: "", change, criteria }, "H");
        const conditions = lines.filter((one) => one.text !== "").map((one) => `- ${one.text}`);
        const list = conditions.length === 0 ? [] : [["H:", ...conditions].join("\n")];
        const expected = [...(change.trim() === "" ? [] : [change.trim()]), ...list].join("\n\n");
        expect(out).toBe(expected);
      }),
      { numRuns: 500 },
    );
  });

  const base = loopOf("scene1");
  const seed = base.themes[0];
  const states: readonly Theme["state"][] = ["merged", "abandoned", "asking", "awaiting_merge", "running", "waiting"];
  const loops = fc.array(
    fc.record({
      themes: fc.array(fc.record({ state: fc.constantFrom(...states), started: fc.boolean() }), { maxLength: 12 }),
      queued: fc.nat({ max: 12 }),
      nextRound: fc.boolean(),
      intake: fc.boolean(),
    }),
    { minLength: 1, maxLength: 3 },
  );

  it("列の数の合計と、進捗とすべての数が等しい", () => {
    fc.assert(
      fc.property(loops, (values) => {
        const boards: readonly LoopBoard[] = values.map((value, n) =>
          loopWith(base, {
            key: `k${String(n)}`,
            round: { ...base.round, phase: value.intake ? "intake" : "themes" },
            nextRound: value.nextRound,
            queued: Array.from({ length: value.queued }, (_, i) => ({
              name: `n${String(i)}`,
              title: new FreeText("q"),
              at: NOW,
            })),
            themes: seed === undefined ? [] : value.themes.map((v, i) => ({ ...seed, ...v, lane: `r1/t${String(i)}` })),
          }),
        );
        const board = boardWith(...boards);
        const columns = kanbanView(boards, { kind: "all" }, JST_OFFSET, [], UNASKED);
        const listed = columns.reduce((sum, c) => sum + c.count, 0);
        expect(headView(board, { kind: "all" }, JST_OFFSET).views[0]?.count).toBe(listed);
        expect(navView(board, { kind: "all" }, [], JST_OFFSET).all.count).toBe(listed);
        const queued = columns.flatMap((c) => c.cards).filter((card) => card.kind === "queued");
        expect(queued).toHaveLength(boards.reduce((sum, loop) => sum + loop.queued.length, 0));
      }),
    );
  });
});

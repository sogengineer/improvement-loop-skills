import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { initialState, type ScreenAction, type ScreenState, screenReducer } from "@/application/screen-state";
import { FreeText } from "@/contract/free-text";
import type { TalkReply } from "@/contract/loop-board.types";
import { type Item, ROUND_LANE, type Route } from "@/domain/route";
import { EMPTY_DRAFT, type SteerDraft, targetKey } from "@/domain/steering";
import { EMPTY_TALK, isWaiting, type Talk } from "@/domain/talk";
import { type SteerView, steerView } from "@/domain/views/steer.view";
import { boardWith, JST_OFFSET, loopOf, loopWith } from "../support/boards";

const base = loopOf("scene1");
const [seed] = base.themes;
const loop = (name: string) =>
  loopWith(base, {
    key: name,
    talks: true,
    nextRound: true,
    themes: seed === undefined ? [] : ["r1/a", "r1/b"].map((lane) => ({ ...seed, lane, state: "running" as const })),
  });
const board = boardWith(loop("k"), loop("l"));

const ITEMS: readonly Item[] = [
  { loop: "k", lane: "r1/a" },
  { loop: "k", lane: ROUND_LANE },
  { loop: "k", lane: "r1/b" },
  { loop: "l", lane: ROUND_LANE },
];
const itemAt = (n: number): Item => ITEMS[n] ?? { loop: "k", lane: ROUND_LANE };
const keyAt = (n: number): string => targetKey(itemAt(n));
const routeOf = (n: number): Route => ({ scope: { kind: "all" }, view: "steer", item: itemAt(n) });

const KINDS = [
  "type",
  "send",
  "said",
  "same",
  "fail",
  "stop",
  "swap",
  "renew",
  "draft",
  "switch",
  "open",
  "add",
  "added",
] as const;
type Kind = (typeof KINDS)[number];
type Step = { readonly kind: Kind; readonly to: number; readonly ok: boolean };
type World = { readonly state: ScreenState; readonly at: number; readonly n: number };

const viewOfWorld = ({ state, at }: World): SteerView =>
  steerView(board, {
    route: routeOf(at),
    detail: null,
    steering: state.steering,
    talk: state.talk,
    from: null,
    offset: JST_OFFSET,
    heading: "h",
    freeText: (text) => new FreeText(text),
  });

const act = (state: ScreenState, ...actions: readonly ScreenAction[]): ScreenState =>
  actions.reduce(screenReducer, state);

function replyOf(kind: Kind, n: number, draft: SteerDraft): TalkReply {
  if (kind === "fail") {
    return { kind: "lost", result: "late", why: null };
  }
  const next = kind === "same" ? draft : { title: `t\n${String(n)}\u0085`, change: `d${String(n)}`, criteria: "" };
  const criteria = next.criteria === "" ? [] : next.criteria.split("\n");
  return { kind: "said", say: `a${String(n)}`, draft: { ...next, criteria } };
}

function actionsOf(world: World, { kind, to, ok }: Step): readonly ScreenAction[] {
  const { state, at, n } = world;
  const key = keyAt(at);
  const item = itemAt(at);
  const draft = state.steering.drafts[key] ?? EMPTY_DRAFT;
  const view = viewOfWorld(world);
  switch (kind) {
    case "type":
      return [{ type: "talkTyped", key, input: ok ? `w${String(n)}` : "" }];
    case "send":
      return [{ type: "talkSent", ask: view.talk?.ask ?? { item, talk: [], draft } }];
    case "said":
    case "same":
    case "fail":
      return [
        {
          type: "talkReplied",
          item: itemAt(to),
          reply: replyOf(kind, n, state.steering.drafts[keyAt(to)] ?? EMPTY_DRAFT),
        },
      ];
    case "stop":
      return [{ type: "talkStopped", key: keyAt(to) }];
    case "swap":
      return [{ type: "draftSwapped", key }];
    case "renew":
      return [{ type: "talkRenewed", key }];
    case "draft":
      return [{ type: "steerDrafted", key, draft: { ...draft, change: `c${String(n)}` } }];
    case "switch":
      return [
        { type: "steerCarried", from: item, to: itemAt(to) },
        { type: "routeChanged", route: routeOf(to) },
      ];
    case "open":
      return [{ type: "routeChanged", route: routeOf(to) }];
    case "add":
      return view.addition === null ? [] : [{ type: "addSent", addition: view.addition }];
    case "added": {
      const target = itemAt(to);
      const addition =
        target.lane === ROUND_LANE
          ? ({ kind: "request", loop: target.loop, title: "t", body: "" } as const)
          : ({ kind: "steer", item: target, text: "t" } as const);
      const sending = state.steering.adds[keyAt(to)]?.kind === "sending";
      return sending ? [{ type: "addReplied", addition, result: ok ? "recorded" : "failed" }] : [];
    }
  }
}

const talkOf = (state: ScreenState, key: string): Talk => state.talk.talks[key] ?? EMPTY_TALK;
const humans = ({ lines, input }: Talk): readonly string[] =>
  [...lines.filter((line) => line.from === "human").map((line) => line.text), input].filter((text) => text !== "");
const allHumans = (state: ScreenState): readonly string[] => Object.values(state.talk.talks).flatMap(humans);
const numbers = (texts: readonly string[]): readonly number[] => texts.map((text) => Number(text.slice(1)));

/** その手で消えてよい人の字。打ち直し・新しく始める・「追加する」が届いた宛先の分だけ */
function removable(before: World, { kind, to, ok }: Step): readonly string[] {
  const own = talkOf(before.state, keyAt(before.at));
  if (kind === "type") {
    return [own.input];
  }
  if (kind === "renew") {
    return own.lines.map((line) => line.text);
  }
  return kind === "added" && ok ? humans(talkOf(before.state, keyAt(to))) : [];
}

/** (a) 送った字は文に1回だけ順に残るか、入力欄にある */
function keptFault(before: World, after: World, step: Step): string | null {
  const now = allHumans(after.state);
  const gone = allHumans(before.state).filter(
    (text) => !(now.includes(text) || removable(before, step).includes(text)),
  );
  if (gone.length > 0 || new Set(now).size !== now.length) {
    return `字が消えたか二重 ${gone.join(" ")} / ${now.join(" ")}`;
  }
  const unordered = Object.values(after.state.talk.talks).some(({ lines }) => {
    const sent = numbers(lines.filter((line) => line.from === "human").map((line) => line.text));
    return sent.some((value, i) => i > 0 && value <= (sent[i - 1] ?? 0));
  });
  return unordered ? "文の順が崩れた" : null;
}

/** (b) 待つ間は、返りと「やめる」のほかで会話も下書きも変わらない */
function frozenFault(before: World, after: World, { kind, to }: Step): string | null {
  const answered = ["said", "same", "fail", "stop"].includes(kind) ? keyAt(to) : null;
  const moved = ITEMS.map((_, n) => keyAt(n)).find(
    (key) =>
      key !== answered &&
      isWaiting(before.state.talk, key) &&
      (talkOf(before.state, key) !== talkOf(after.state, key) ||
        before.state.steering.drafts[key] !== after.state.steering.drafts[key]),
  );
  return moved === undefined ? null : `待つ間に変わった ${moved}`;
}

/** (c) 続けて2回戻すと元の下書き */
function swapFault({ state, at }: World): string | null {
  const key = keyAt(at);
  const swap: ScreenAction = { type: "draftSwapped", key };
  const once = act(state, swap);
  if (once === state) {
    return null;
  }
  const twice = act(once, swap).steering.drafts[key] ?? EMPTY_DRAFT;
  const same = JSON.stringify(twice) === JSON.stringify(state.steering.drafts[key] ?? EMPTY_DRAFT);
  return same ? null : "2回戻しても元にならない";
}

const hasDraft = (state: ScreenState, key: string): boolean => {
  const draft = state.steering.drafts[key] ?? EMPTY_DRAFT;
  return `${draft.change}${draft.criteria}` !== "";
};
const hasTalk = (state: ScreenState, key: string): boolean =>
  talkOf(state, key).lines.length > 0 || talkOf(state, key).input !== "";

/** (d) 宛先を替えたとき、下書きと会話の片方だけが移らない */
function togetherFault(before: World, after: World, { kind, to }: Step): string | null {
  const [source, target] = [keyAt(before.at), keyAt(to)];
  if (kind !== "switch" || source === target || !hasDraft(before.state, source) || !hasTalk(before.state, source)) {
    return null;
  }
  return hasDraft(after.state, source) === hasTalk(after.state, source) ? null : "下書きと会話が離れた";
}

/** (e) TalkView.ask があるときだけ、送る操作で状態が替わる */
function askFault(before: World, after: World, { kind }: Step): string | null {
  if (kind !== "send") {
    return null;
  }
  const able = viewOfWorld(before).talk?.ask != null;
  return able === (before.state !== after.state) ? null : `ask があるか ${String(able)} と、替わるかが食い違う`;
}

/** (f) 下書きの題は1行。改行などの制御文字が残ると、ボタンは押せるのに配る側が断る */
function titleFault({ state }: World): string | null {
  const broken = Object.values(state.steering.drafts).some(({ title }) => /\p{Cc}/u.test(title));
  return broken ? "下書きの題に制御文字がある" : null;
}

function run(steps: readonly Step[]): string | null {
  let world: World = { state: initialState(routeOf(0)), at: 0, n: 1 };
  for (const step of steps) {
    const state = act(world.state, ...actionsOf(world, step));
    const at = step.kind === "switch" || step.kind === "open" ? step.to : world.at;
    const next: World = { state, at, n: world.n + 1 };
    const fault =
      keptFault(world, next, step) ??
      frozenFault(world, next, step) ??
      swapFault(next) ??
      togetherFault(world, next, step) ??
      askFault(world, next, step) ??
      titleFault(next);
    if (fault !== null) {
      return `${fault}（${step.kind} の後）`;
    }
    world = next;
  }
  return null;
}

const step = fc.record({
  kind: fc.constantFrom(...KINDS, "type", "type", "send", "send"),
  to: fc.oneof({ weight: 3, arbitrary: fc.constant(0) }, { weight: 2, arbitrary: fc.nat({ max: 3 }) }),
  ok: fc.boolean(),
});

describe("会話の性質", () => {
  it("どんな操作の並びでも、字は消えず、待つ間は変わらず、下書きと会話は離れず、題は1行のまま", () => {
    fc.assert(
      fc.property(fc.array(step, { maxLength: 30, size: "max" }), (steps) => {
        expect(run(steps)).toBeNull();
      }),
      { numRuns: 1500 },
    );
  });
});

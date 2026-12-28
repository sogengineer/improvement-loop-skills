import type { Board, FreeText, LoopBoard, Theme } from "@/contract/loop-board.types";
import { cardMark, type Mark } from "@/domain/marks";
import type { OpenDetail } from "@/domain/open-detail";
import type { LoadKind } from "@/domain/poll-plan";
import { formatRoute, type Item, ROUND_LANE, type Route, type Scope } from "@/domain/route";
import { loopsIn } from "@/domain/scope";
import {
  type Adding,
  type Addition,
  additionOf,
  draftedKeys,
  EMPTY_DRAFT,
  lackOf,
  type SteerDraft,
  type SteerFailure,
  type SteeringState,
  type SteerLack,
  steerText,
  targetKey,
} from "@/domain/steering";
import { isWaiting, type TalkState, talkedKeys } from "@/domain/talk";
import type { StopName } from "@/domain/views/handoff.view";
import { isSettled } from "@/domain/views/kanban.view";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";
import { type TalkView, talkView } from "@/domain/views/talk.view";

/** 新設: 宛先1つ。title が null なら、そのループの次の周（流用しない） */
export type SteerTarget = {
  readonly id: string;
  readonly item: Item;
  readonly title: FreeText | null;
  readonly mark: Mark | null;
  readonly stop: StopName | null;
};

/** 新設: ループ1つ分の宛先（流用しない） */
export type SteerGroup = { readonly key: string; readonly loop: LoopTitle; readonly targets: readonly SteerTarget[] };

/** 新設: 選んだ宛先のいま（流用しない） */
export type SteerNow =
  | { readonly kind: "round"; readonly queued: readonly { readonly id: string; readonly title: FreeText }[] }
  | { readonly kind: "waiting"; readonly load: Exclude<LoadKind, "ok"> }
  | {
      readonly kind: "theme";
      readonly added: readonly { readonly id: string; readonly text: FreeText; readonly done: boolean }[];
      readonly criteria: readonly FreeText[] | null;
    };

/** 新設: 追加の指定の画面の見せる形（流用しない） */
export type SteerView = {
  readonly key: string;
  readonly groups: readonly SteerGroup[];
  readonly target: SteerTarget | null;
  readonly place: { readonly project: string; readonly loop: LoopTitle } | null;
  readonly now: SteerNow | null;
  readonly refused: SteerFailure | null;
  readonly round: Item | null;
  readonly draft: SteerDraft;
  readonly lack: SteerLack | null;
  readonly addition: Addition | null;
  readonly adding: Adding | null;
  readonly back: string;
  readonly seen: string | null;
  readonly talk: TalkView | null;
  readonly mended: readonly (keyof SteerDraft)[];
  readonly swaps: boolean;
  readonly frozen: boolean;
};

/** 新設: 追加の指定の画面を組む、板の外の値（流用しない） */
export type SteerLook = {
  readonly route: Route;
  readonly detail: OpenDetail | null;
  readonly steering: SteeringState;
  readonly from: Route | null;
  readonly offset: number;
  readonly heading: string;
  readonly talk: TalkState;
  readonly freeText: (text: string) => FreeText;
};

export const isSteerable = (theme: Theme): boolean => !isSettled(theme) && theme.state !== "awaiting_merge";

const roundOf = (loop: LoopBoard): Item => ({ loop: loop.key, lane: ROUND_LANE });

/** 範囲に次の周が1つだけなら宛先にする。進行中の要求は自動では選ばない */
export function steerHref(board: Board, scope: Scope): string | null {
  const loops = loopsIn(board, scope);
  const [first, ...rest] = loops.filter((loop) => loop.nextRound);
  if (first === undefined && !loops.some((loop) => loop.themes.some(isSteerable))) {
    return null;
  }
  const item = first !== undefined && rest.length === 0 ? roundOf(first) : null;
  return formatRoute({ scope, view: "steer", item });
}

function themeTarget(loop: LoopBoard, theme: Theme): SteerTarget {
  const item = { loop: loop.key, lane: theme.lane };
  const { state, lap, step, started, title } = theme;
  const names = new Map(loop.steps.map((s) => [s.id, s.name]));
  return {
    id: targetKey(item),
    item,
    title,
    mark: cardMark({ state, lap, step, started, draft: false }),
    stop: { name: String(names.get(step)), lap: lap > 1 ? lap : null },
  };
}

/** kept（選んでいる宛先と書きかけのある宛先）は、送れなくなっても一覧に残す */
function targetsOf(loop: LoopBoard, kept: ReadonlySet<string>): readonly SteerTarget[] {
  const keeps = (lane: string): boolean => kept.has(targetKey({ loop: loop.key, lane }));
  const round = roundOf(loop);
  const next: readonly SteerTarget[] =
    loop.nextRound || keeps(ROUND_LANE)
      ? [{ id: targetKey(round), item: round, title: null, mark: null, stop: null }]
      : [];
  const themes = [...loop.themes, ...loop.past.filter((theme) => keeps(theme.lane))];
  const open = themes.filter((theme) => isSteerable(theme) || keeps(theme.lane));
  return [...next, ...open.map((theme) => themeTarget(loop, theme))];
}

/** 範囲の外のループの宛先を選んでいれば、そのループも足す */
function listedLoops(board: Board, { scope, item }: Route): readonly LoopBoard[] {
  const loops = loopsIn(board, scope);
  const outside = board.loops.flatMap((loop) =>
    loop.kind === "read" && loop.key === item?.loop && !loops.includes(loop) ? [loop] : [],
  );
  return [...loops, ...outside];
}

/** 新設: 選んだ宛先と、それを持つループ（流用しない） */
type Chosen = { readonly loop: LoopBoard; readonly target: SteerTarget };

function nowOf({ loop, target }: Chosen, detail: OpenDetail | null): SteerNow {
  if (target.title === null) {
    return { kind: "round", queued: loop.queued.map(({ name, title }) => ({ id: name, title })) };
  }
  const data = detail?.theme.data ?? null;
  if (data === null) {
    const load = detail?.theme.load ?? "loading";
    return { kind: "waiting", load: load === "ok" ? "loading" : load };
  }
  const added = data.steering.items.map(({ text, done }, i) => ({ id: `steer-${String(i + 1)}`, text, done }));
  return { kind: "theme", added, criteria: data.criteria };
}

/** 送れるかを決めるのは配る側。読めていない間は止めない */
function refusedOf({ loop, target }: Chosen, detail: OpenDetail | null): SteerFailure | null {
  if (target.title === null) {
    return loop.nextRound ? null : "no_round";
  }
  return detail?.theme.data?.steering.refused || null;
}

/** 宛先が決まると分かる値。無ければ全部 null */
function chosenParts(
  chosen: Chosen | null,
  detail: OpenDetail | null,
  offset: number,
): Pick<SteerView, "target" | "place" | "now" | "refused" | "round"> {
  if (chosen === null) {
    return { target: null, place: null, now: null, refused: null, round: null };
  }
  const { loop, target } = chosen;
  const refused = refusedOf(chosen, detail);
  const switches = refused !== null && target.title !== null && loop.nextRound;
  return {
    target,
    place: { project: loop.project.name, loop: loopTitle(loop, offset) },
    now: nowOf(chosen, detail),
    refused,
    round: switches ? roundOf(loop) : null,
  };
}

/** 戻る先と、届いた物を見る先。要求は引き出し、次の周と宛先なしは進捗 */
function linksOf(target: SteerTarget | null, { route, from }: SteerLook): Pick<SteerView, "back" | "seen"> {
  const item = target === null || target.title === null ? null : target.item;
  const seen = formatRoute({ scope: route.scope, item });
  return { back: from === null ? seen : formatRoute(from), seen: target === null ? null : seen };
}

/** 押せるときだけ送る操作を入れる。断りと同じ訳の失敗は、2か所に出さない */
function formOf(
  parts: Pick<SteerView, "target" | "refused">,
  key: string,
  { steering, heading, talk }: SteerLook,
): Pick<SteerView, "draft" | "lack" | "addition" | "adding"> {
  const { target, refused } = parts;
  const draft = steering.drafts[key] ?? EMPTY_DRAFT;
  const text = steerText(draft, heading);
  const lack = lackOf(target?.item ?? null, draft, text);
  const adding = steering.adds[key] ?? null;
  const busy = adding?.kind === "sending" || isWaiting(talk, key);
  const held = target === null || lack !== null || refused !== null || busy;
  return {
    draft,
    lack,
    addition: held ? null : additionOf(target.item, draft, text),
    adding: adding?.kind === "failed" && adding.result === refused ? null : adding,
  };
}

/** 会話の形にするのは、選んだループ（宛先が無ければ一覧のどれか）が会話できるときだけ */
function talkOf(
  item: Item | null,
  key: string,
  talks: boolean,
  { steering, talk, freeText }: SteerLook,
): Pick<SteerView, "talk" | "mended" | "swaps" | "frozen"> {
  const sending = steering.adds[key]?.kind === "sending";
  const frozen = sending || isWaiting(talk, key);
  if (!talks) {
    return { talk: null, mended: [], swaps: false, frozen };
  }
  const own = talk.talks[key];
  return {
    talk: talkView({ desk: { steering, talk }, key, item, sending, freeText }),
    mended: own?.mended ?? [],
    swaps: Boolean(own?.before),
    frozen,
  };
}

export function steerView(board: Board, look: SteerLook): SteerView {
  const { route, detail, offset } = look;
  const key = targetKey(route.item);
  const kept = new Set([key, ...draftedKeys(look.steering), ...talkedKeys(look.talk)]);
  const listed = listedLoops(board, route).map((loop) => ({ loop, targets: targetsOf(loop, kept) }));
  const shown = listed.filter(({ targets }) => targets.length > 0);
  const groups = shown.map(({ loop, targets }) => ({ key: loop.key, loop: loopTitle(loop, offset), targets }));
  const [chosen] = listed.flatMap(({ loop, targets }) =>
    targets.filter((target) => target.id === key).map((target) => ({ loop, target })),
  );
  const parts = chosenParts(chosen ?? null, detail, offset);
  const talks = chosen?.loop.talks ?? shown.some(({ loop }) => loop.talks);
  const talking = talkOf(parts.target?.item ?? null, key, talks, look);
  return { key, groups, ...parts, ...formOf(parts, key, look), ...talking, ...linksOf(parts.target, look) };
}

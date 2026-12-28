import type { FreeText, LoopBoard, Pulls, StepId, Theme } from "@/contract/loop-board.types";
import { formatClock, formatDay, type Span, spanOf } from "@/domain/durations";
import { cardMark, type Mark } from "@/domain/marks";
import type { LoadKind } from "@/domain/poll-plan";
import { type PrRef, prRefs } from "@/domain/pr-ref";
import { askedOf, type PullState, type PullTable, pullState } from "@/domain/pulls";
import { formatRoute, type Scope, viewOf } from "@/domain/route";
import { itemKey } from "@/domain/sending";
import { additionKey, type QueuedRequest } from "@/domain/steering";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";

export type ColumnId = "intake" | "design" | "implement" | "checkAndReview" | "merge";

export const COLUMNS: readonly ColumnId[] = ["intake", "design", "implement", "checkAndReview", "merge"];

export const COLUMN_LIMIT = 8;

const STEP_COLUMN: Readonly<Record<StepId, ColumnId>> = {
  intake: "design",
  design: "design",
  implement: "implement",
  check: "checkAndReview",
  review: "checkAndReview",
  accept: "checkAndReview",
  publish: "checkAndReview",
  retro: "checkAndReview",
};

export const isSettled = (theme: Theme): boolean => theme.state === "merged" || theme.state === "abandoned";

export const isMine = (theme: Theme): boolean => theme.state === "asking" || theme.state === "escalated";

const isNew = (theme: Theme): boolean => theme.state === "waiting" && !theme.started;

export function columnOf(theme: Theme): ColumnId {
  if (theme.state === "awaiting_merge") {
    return "merge";
  }
  return isNew(theme) ? "intake" : STEP_COLUMN[theme.step];
}

/** 新設: PR の見込み。時刻か、残りの長さ（流用しない） */
export type Eta = { readonly kind: "at"; readonly clock: string } | { readonly kind: "in"; readonly span: Span };

/** 新設: カードがどのリポジトリ・ループの物か。見分けが要らない方は null（流用しない） */
export type Place = { readonly repo: string | null; readonly loop: LoopTitle | null };

/** 新設: カードの下の行の1つ分。日本語は ui-labels が持つ（流用しない） */
export type Foot =
  | { readonly kind: "answer" }
  | { readonly kind: "next" }
  | { readonly kind: "redo"; readonly lap: number }
  | { readonly kind: "slice"; readonly at: number; readonly total: number }
  | { readonly kind: "eta"; readonly eta: Eta }
  | { readonly kind: "since"; readonly clock: string }
  | { readonly kind: "steers"; readonly count: number };

type CardBase = {
  readonly key: string;
  readonly href: string;
  readonly title: FreeText;
  readonly human: boolean;
  readonly place: Place;
};

/** 新設: マージ待ちでないテーマのカードの見せる形（流用しない） */
export type WorkCard = CardBase & {
  readonly kind: "work";
  readonly mark: Mark;
  readonly summary: FreeText | null;
  readonly mine: boolean;
  readonly wake: string | null;
  readonly foot: readonly Foot[];
};

/** 新設: マージ待ちのカードの見せる形。PR の今の様子を持ち、概要は持たない。押すと完了の画面へ移る（流用しない） */
export type MergeCard = CardBase & {
  readonly kind: "merge";
  readonly state: PullState;
  readonly after: readonly number[];
  readonly prs: readonly PrRef[];
};

/** 新設: 受け付け中のループの、押せないカード。テーマがまだ無い（流用しない） */
export type IntakeCard = { readonly kind: "intake"; readonly key: string; readonly place: Place };

/** 新設: 次の周へ回す要求のカード。unread は次の周が無く、もう読まれない（流用しない） */
export type QueuedCard = {
  readonly kind: "queued";
  readonly key: string;
  readonly queued: QueuedRequest;
  readonly day: string;
  readonly clock: string;
  readonly unread: boolean;
  readonly place: Place;
};

export type Card = WorkCard | MergeCard | IntakeCard | QueuedCard;

/** 新設: 列1つ分。count は受け付け中を数えず、ready はマージ待ちの列で聞けている間だけ持つ（流用しない） */
export type ColumnView = {
  readonly id: ColumnId;
  readonly count: number;
  readonly cards: readonly Card[];
  readonly hidden: number;
  readonly ready: number | null;
};

/** 新設: カードに重ねる GitHub の様子（流用しない: DoneLook と違い、探す字や開いた要求を持たない） */
export type KanbanPulls = {
  readonly table: PullTable;
  readonly pulls: Pulls | null;
  readonly pullsLoad: LoadKind;
};

/** 新設: テーマと、それを持つループ（流用しない） */
type Held = { readonly loop: LoopBoard; readonly theme: Theme };

/** 新設: カードを作る間だけ使う、範囲から決まる値（流用しない） */
type Frame = {
  readonly scope: Scope;
  readonly offset: number;
  readonly manyRepos: boolean;
  readonly manyLoops: boolean;
  readonly github: KanbanPulls;
};

/** 範囲に1つしか無い物の名は、どのカードでも同じ字になるので出さない */
const placeOf = (loop: LoopBoard, { offset, manyRepos, manyLoops }: Frame): Place => ({
  repo: manyRepos ? loop.repo.name : null,
  loop: manyLoops ? loopTitle(loop, offset) : null,
});

function etaOf(theme: Theme, offset: number): Eta | null {
  const forecast = theme.forecast;
  if (forecast !== null && forecast.at !== null) {
    return { kind: "at", clock: formatClock(forecast.at, offset) };
  }
  if (forecast !== null && forecast.minutes !== null) {
    return { kind: "in", span: spanOf(forecast.minutes) };
  }
  return null;
}

function sliceFoot(theme: Theme): readonly Foot[] {
  const slices = theme.slices;
  if (columnOf(theme) !== "implement" || slices === null || slices.total < 2) {
    return [];
  }
  return [{ kind: "slice", at: Math.min(slices.done + 1, slices.total), total: slices.total }];
}

function timeFoot(theme: Theme, offset: number): readonly Foot[] {
  const eta = etaOf(theme, offset);
  if (eta !== null) {
    return [{ kind: "eta", eta }];
  }
  return theme.state === "running" ? [{ kind: "since", clock: formatClock(theme.since, offset) }] : [];
}

/** 対応待ちと始めていない物は、次に何が起きるかだけを出す */
function stateFoot(theme: Theme, offset: number): readonly Foot[] {
  if (isMine(theme)) {
    return [{ kind: "answer" }];
  }
  if (isNew(theme)) {
    return [{ kind: "next" }];
  }
  const redo: readonly Foot[] = theme.lap > 1 ? [{ kind: "redo", lap: theme.lap }] : [];
  return [...redo, ...sliceFoot(theme), ...timeFoot(theme, offset)];
}

/** まだ取り込んでいない追加の指定は、どの状態でも最後に足す */
function footOf(theme: Theme, offset: number): readonly Foot[] {
  const steers: readonly Foot[] = theme.steers > 0 ? [{ kind: "steers", count: theme.steers }] : [];
  return [...stateFoot(theme, offset), ...steers];
}

function baseOf({ loop, theme }: Held, frame: Frame, view?: "done"): CardBase {
  const item = { loop: loop.key, lane: theme.lane };
  return {
    key: itemKey(item),
    href: formatRoute({ scope: frame.scope, item, ...viewOf(view) }),
    title: theme.title,
    human: theme.human,
    place: placeOf(loop, frame),
  };
}

function pullStateOf({ loop, theme }: Held, { github }: Frame): PullState {
  const pulls = github.table.get(itemKey({ loop: loop.key, lane: theme.lane })) ?? [];
  return pullState(theme, pulls, askedOf(github, loop.repo.id));
}

function mergeCard(held: Held, frame: Frame): MergeCard {
  const { loop, theme } = held;
  const after = theme.prs.flatMap((pr) => pr.after);
  const state = pullStateOf(held, frame);
  return { ...baseOf(held, frame, "done"), kind: "merge", state, after, prs: prRefs(loop, theme) };
}

function cardOf(held: Held, frame: Frame): Card {
  const { theme } = held;
  if (theme.state === "awaiting_merge") {
    return mergeCard(held, frame);
  }
  const { state, lap, step, started } = theme;
  return {
    ...baseOf(held, frame),
    kind: "work",
    mark: cardMark({ state, lap, step, started, draft: false }),
    summary: theme.summary,
    mine: isMine(theme),
    wake: theme.wakeAt === null ? null : formatClock(theme.wakeAt, frame.offset),
    foot: footOf(theme, frame.offset),
  };
}

function rank(theme: Theme): number {
  if (isMine(theme)) {
    return 0;
  }
  if (theme.state === "running") {
    return 1;
  }
  return theme.state === "received" ? 2 : 3;
}

const orderOf = (theme: Theme): number =>
  Math.min(...theme.prs.map((pr) => pr.order ?? Number.MAX_SAFE_INTEGER), Number.MAX_SAFE_INTEGER);

/** マージ待ちの並び。完了の一覧も同じ順にする */
export const byMergeOrder = (a: Theme, b: Theme): number => orderOf(a) - orderOf(b);

/** マージ待ちはループの並びを崩さず、その中だけを順の番号で並べる */
function inColumn(loops: readonly LoopBoard[], column: ColumnId): readonly Held[] {
  const perLoop = loops.map((loop) =>
    loop.themes.filter((theme) => !isSettled(theme) && columnOf(theme) === column).map((theme) => ({ loop, theme })),
  );
  if (column === "merge") {
    return perLoop.flatMap((held) => held.toSorted((a, b) => byMergeOrder(a.theme, b.theme)));
  }
  return perLoop.flat().toSorted((a, b) => rank(a.theme) - rank(b.theme) || a.theme.since - b.theme.since);
}

function intakeCards(loops: readonly LoopBoard[], frame: Frame): readonly IntakeCard[] {
  return loops
    .filter((loop) => loop.round.phase === "intake" && loop.runner.state === "working")
    .map((loop) => ({ kind: "intake", key: loop.key, place: placeOf(loop, frame) }));
}

function queuedCards(loops: readonly LoopBoard[], frame: Frame): readonly QueuedCard[] {
  return loops.flatMap((loop) =>
    loop.queued.map(({ name, title, at }): QueuedCard => {
      const queued = { loop: loop.key, name, title };
      return {
        kind: "queued",
        key: additionKey({ kind: "cancel", loop: loop.key, name }),
        queued,
        day: formatDay(at, frame.offset),
        clock: formatClock(at, frame.offset),
        unread: !loop.nextRound,
        place: placeOf(loop, frame),
      };
    }),
  );
}

/** 進捗とすべての数。列の数の合計と合うように、次の周へ回す要求も数える */
export const goingCount = (loops: readonly LoopBoard[]): number =>
  loops.reduce((sum, loop) => sum + loop.themes.filter((theme) => !isSettled(theme)).length + loop.queued.length, 0);

/** 畳んでも、あなたの対応待ちのカードは全部見せる（番は先頭に並ぶ） */
function shownCount(held: readonly Held[], folds: boolean): number {
  const mine = held.filter(({ theme }) => isMine(theme)).length;
  return folds && held.length > COLUMN_LIMIT ? Math.max(COLUMN_LIMIT, mine) : held.length;
}

/** 畳んで隠れたカードも数える。聞けていない間に数を出すと、0件に見える */
function readyOf(held: readonly Held[], frame: Frame): number | null {
  if (frame.github.pullsLoad !== "ok") {
    return null;
  }
  return held.filter((one) => pullStateOf(one, frame) === "ready").length;
}

/** loops は loopsIn の並び（新しい順） */
export function kanbanView(
  loops: readonly LoopBoard[],
  scope: Scope,
  offset: number,
  unfolded: readonly string[],
  github: KanbanPulls,
): readonly ColumnView[] {
  const manyRepos = new Set(loops.map((loop) => loop.repo.id)).size > 1;
  const frame: Frame = { scope, offset, manyRepos, manyLoops: loops.length > 1, github };
  return COLUMNS.map((id): ColumnView => {
    const held = inColumn(loops, id);
    const shown = shownCount(held, !unfolded.includes(id));
    const intake = id === "intake" ? intakeCards(loops, frame) : [];
    const queued = id === "intake" ? queuedCards(loops, frame) : [];
    return {
      id,
      count: queued.length + held.length,
      cards: [...intake, ...queued, ...held.slice(0, shown).map((one) => cardOf(one, frame))],
      hidden: held.length - shown,
      ready: id === "merge" ? readyOf(held, frame) : null,
    };
  });
}

/** 受け付け中のループの見送りは、決まる前なので出さない */
export function foldsView(loops: readonly LoopBoard[]): {
  readonly deferred: readonly { readonly key: string; readonly title: FreeText; readonly reconsider: FreeText }[];
} {
  const deferred = loops
    .filter((loop) => loop.round.phase !== "intake")
    .flatMap((loop) => loop.deferred.map((entry, i) => ({ key: JSON.stringify([loop.key, i]), ...entry })));
  return { deferred };
}

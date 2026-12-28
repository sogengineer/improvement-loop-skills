import type { Board, FreeText, LoopBoard, Pull, Pulls, Theme } from "@/contract/loop-board.types";
import type { MergeTarget } from "@/domain/changes";
import { type Moment, momentOf } from "@/domain/durations";
import { MERGE_LIMIT, mergeables } from "@/domain/merging";
import type { OpenDetail } from "@/domain/open-detail";
import type { LoadKind } from "@/domain/poll-plan";
import { askedOf, type PullState, type PullTable, pullState, pullTable } from "@/domain/pulls";
import { formatRoute, type Item, type Scope } from "@/domain/route";
import { everyLoopIn } from "@/domain/scope";
import { itemKey } from "@/domain/sending";
import { byMergeOrder } from "@/domain/views/kanban.view";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";
import { type MergeAskRow, type MergeNote, mergeAskRow, mergeNote, numberedPrs } from "@/domain/views/merge.view";

/** 新設: 完了の一覧のまとまり（流用しない: カンバンの列とは分け方が違う） */
export type DoneGroup = "awaiting" | "merged" | "abandoned";

const GROUPS: readonly DoneGroup[] = ["awaiting", "merged", "abandoned"];

export const DONE_LIMIT = 20;

/** 新設: 完了の一覧の1行。at は、待ちは PR ができた時刻、終わりは終わった時刻（流用しない） */
export type DoneRow = {
  readonly key: string;
  readonly href: string;
  readonly title: FreeText;
  readonly prs: readonly { readonly repo: string | null; readonly number: number }[];
  readonly loop: LoopTitle | null;
  readonly at: Moment | null;
  readonly state: PullState;
  readonly selected: boolean;
  readonly pick: "on" | "off" | "locked" | null;
};

/** 新設: まとまりの見出しの右のまとめて選ぶ操作。keys は見えていて選べる要求（流用しない） */
export type DoneEvery = { readonly kind: "pick"; readonly keys: readonly string[] } | { readonly kind: "clear" };

/** 新設: まとまり1つ分。count は探した後の数（流用しない） */
export type DoneSection = {
  readonly id: DoneGroup;
  readonly count: number;
  readonly rows: readonly DoneRow[];
  readonly hidden: number;
  readonly every: DoneEvery | null;
};

/** 新設: 完了の一覧の全部（流用しない） */
export type DoneView = {
  readonly sections: readonly DoneSection[];
  readonly empty: "none" | "noMatch" | null;
  readonly unknown: readonly string[];
  readonly picks: readonly MergeAskRow[];
  readonly note: MergeNote | null;
};

/** 新設: 一覧の形を決める、板の外の値（流用しない） */
export type DoneLook = {
  readonly pulls: Pulls | null;
  readonly pullsLoad: LoadKind;
  readonly query: string;
  readonly filter: "all" | DoneGroup;
  readonly unfolded: readonly string[];
  readonly open: OpenDetail | null;
  readonly now: number;
  readonly offset: number;
  readonly picked: readonly string[];
  readonly closedNote: number | null;
};

/** 新設: 要求と、それを持つループ（流用しない: 前の周の要求も持つ） */
type Held = { readonly loop: LoopBoard; readonly theme: Theme };

const GROUP_STATES: Readonly<Record<DoneGroup, Theme["state"]>> = {
  awaiting: "awaiting_merge",
  merged: "merged",
  abandoned: "abandoned",
};

const endedOf = ({ theme }: Held): number => theme.endedAt ?? 0;

/** loops は新しい順。待ちはカンバンの列と同じ並び、終わりは新しい順で、同じなら新しいループが先 */
function heldIn(loops: readonly LoopBoard[], group: DoneGroup): readonly Held[] {
  const perLoop = loops.map((loop) =>
    [...loop.themes, ...loop.past]
      .filter((theme) => theme.state === GROUP_STATES[group])
      .map((theme) => ({ loop, theme })),
  );
  return group === "awaiting"
    ? perLoop.flatMap((held) => held.toSorted((a, b) => byMergeOrder(a.theme, b.theme)))
    : perLoop.flat().toSorted((a, b) => endedOf(b) - endedOf(a));
}

const itemOf = ({ loop, theme }: Held): Item => ({ loop: loop.key, lane: theme.lane });

/** 一覧に並ぶ順の要求。前のループと前の周も入る */
export function doneItems(board: Board, scope: Scope): readonly Item[] {
  const loops = everyLoopIn(board, scope);
  return GROUPS.flatMap((group) => heldIn(loops, group).map(itemOf));
}

/** 頭の行の切り替えに添える数。進捗のマージ待ちの列と同じ物を数える */
export const awaitingCount = (board: Board, scope: Scope): number =>
  heldIn(everyLoopIn(board, scope), "awaiting").length;

/** 題か、PR の番号の頭で探す。全角の番号でも当たるようにそろえる */
function matches({ theme }: Held, query: string): boolean {
  const number = query.normalize("NFKC").replace(/^#/, "");
  return (
    theme.title.mentions(query) || theme.prs.some((pr) => pr.number !== null && String(pr.number).startsWith(number))
  );
}

/** 新設: 行を作る間だけ使う値（流用しない） */
type Frame = DoneLook & {
  readonly scope: Scope;
  readonly table: PullTable;
  readonly able: ReadonlyMap<string, MergeTarget>;
  readonly manyLoops: boolean;
};

function atOf({ theme }: Held, pulls: readonly Pull[], frame: Frame): Moment | null {
  const opened = pulls.map((p) => p.openedAt);
  const first = opened.length === 0 ? null : Math.min(...opened);
  const at = theme.state === "awaiting_merge" ? first : theme.endedAt;
  return at === null ? null : momentOf(at, frame.now, frame.offset);
}

/** ブラウザ版はマージできないので、チェックの欄そのものを出さない */
function pickOf({ theme }: Held, key: string, frame: Frame): DoneRow["pick"] {
  if (theme.state !== "awaiting_merge" || frame.pulls?.canMerge !== true) {
    return null;
  }
  if (!frame.able.has(key)) {
    return "locked";
  }
  return frame.picked.includes(key) ? "on" : "off";
}

/** 上限を超える分を鍵に入れると、押しても全部は選べず「選択を外す」に替わらない */
function everyOf(rows: readonly DoneRow[]): DoneEvery | null {
  const able = rows.filter((row) => row.pick === "on" || row.pick === "off").slice(0, MERGE_LIMIT);
  if (able.length === 0) {
    return null;
  }
  return able.every((row) => row.pick === "on")
    ? { kind: "clear" }
    : { kind: "pick", keys: able.map((row) => row.key) };
}

/** 選んだ要求は、探して隠れていても確かめの窓に並べる */
function picksOf(loops: readonly LoopBoard[], frame: Frame): readonly MergeAskRow[] {
  return heldIn(loops, "awaiting").flatMap((held) => {
    const key = itemKey(itemOf(held));
    const pulls = frame.table.get(key) ?? [];
    return frame.picked.includes(key) && frame.able.has(key) ? [mergeAskRow(held.loop, held.theme, pulls)] : [];
  });
}

function rowOf(held: Held, frame: Frame): DoneRow {
  const { loop, theme } = held;
  const item = itemOf(held);
  const key = itemKey(item);
  const pulls = frame.table.get(key) ?? [];
  return {
    key,
    href: formatRoute({ scope: frame.scope, view: "done", item }),
    title: theme.title,
    prs: numberedPrs(loop, theme),
    loop: frame.manyLoops ? loopTitle(loop, frame.offset) : null,
    at: atOf(held, pulls, frame),
    state: pullState(theme, pulls, askedOf(frame, loop.repo.id)),
    selected: frame.open !== null && itemKey(frame.open.item) === key,
    pick: pickOf(held, key, frame),
  };
}

function sectionOf(id: DoneGroup, held: readonly Held[], frame: Frame): DoneSection {
  const shown = frame.unfolded.includes(id) ? held : held.slice(0, DONE_LIMIT);
  const rows = shown.map((one) => rowOf(one, frame));
  return { id, count: held.length, rows, hidden: held.length - shown.length, every: everyOf(rows) };
}

/** 聞けなかったリポジトリのうち、見ている範囲の物の名 */
function unknownIn(loops: readonly LoopBoard[], pulls: Pulls | null): readonly string[] {
  const unknown = new Set(pulls?.unknown ?? []);
  return [...new Set(loops.filter((loop) => unknown.has(loop.repo.id)).map((loop) => loop.repo.name))];
}

function emptyOf(total: number, sections: readonly DoneSection[]): DoneView["empty"] {
  if (total === 0) {
    return "none";
  }
  return sections.length === 0 ? "noMatch" : null;
}

export function doneView(board: Board, scope: Scope, look: DoneLook): DoneView {
  const loops = everyLoopIn(board, scope);
  const frame: Frame = {
    ...look,
    scope,
    table: pullTable(look.pulls, look.open),
    able: mergeables(board, look.pulls, look.open),
    manyLoops: loops.length > 1,
  };
  const query = look.query.trim();
  const groups = GROUPS.filter((group) => look.filter === "all" || look.filter === group);
  const sections = groups.flatMap((group) => {
    const held = heldIn(loops, group).filter((one) => query === "" || matches(one, query));
    return held.length === 0 ? [] : [sectionOf(group, held, frame)];
  });
  return {
    sections,
    empty: emptyOf(doneItems(board, scope).length, sections),
    unknown: unknownIn(loops, look.pulls),
    picks: picksOf(loops, frame),
    note: mergeNote(board, scope, look.pulls, look.closedNote),
  };
}

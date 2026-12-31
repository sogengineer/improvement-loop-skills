import type { Board, BodyPart, FreeText, Pull, PullDetail, Pulls, Theme } from "@/contract/loop-board.types";
import type { Changes } from "@/domain/changes";
import { type Moment, momentOf } from "@/domain/durations";
import type { MakeBoard } from "@/domain/make";
import { isMerging } from "@/domain/merging";
import type { OpenDetail } from "@/domain/open-detail";
import type { LoadKind } from "@/domain/poll-plan";
import { type PrRef, prRefs, repoName } from "@/domain/pr-ref";
import { askedOf, heardDetail, numberedCount, type PullState, type PullTable, pullState } from "@/domain/pulls";
import { formatRoute, type Item, type Scope } from "@/domain/route";
import { themeAt } from "@/domain/scope";
import { itemKey } from "@/domain/sending";
import { solvePlan } from "@/domain/solve";
import { NO_VIDEO, type VideoBoard } from "@/domain/video";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";
import { type MakeView, makeView } from "@/domain/views/make.view";
import { type PullActing, pullActing } from "@/domain/views/pull-acts.view";
import { type VideoView, videoView } from "@/domain/views/video.view";

/** 新設: まだ読めていない中身の様子（流用しない） */
type Waiting = { readonly kind: "waiting"; readonly load: LoadKind };

/** 新設: 事実の表に出す、PR を合わせた値（流用しない） */
export type PullFacts = {
  readonly repos: number;
  readonly files: number;
  readonly additions: number;
  readonly deletions: number;
  readonly opened: Moment;
  readonly checks:
    | { readonly kind: "passed" | "running" | "none" | "unknown" }
    | { readonly kind: "failed"; readonly names: readonly FreeText[] };
};

/** 新設: PR 1つの題と本文（流用しない） */
export type PrView = {
  readonly repo: string;
  readonly number: number;
  readonly url: string | null;
  readonly title: FreeText;
  readonly body: readonly BodyPart[];
};

/** 新設: 完了の画面の、右の詳しい中身（流用しない: 引き出しは道と対応待ちを持つ） */
export type PullView = {
  readonly key: string;
  readonly title: FreeText;
  readonly place: { readonly project: string; readonly loop: LoopTitle };
  readonly list: string;
  readonly progress: string;
  readonly state: PullState | "going";
  readonly human: boolean;
  readonly why: Waiting | { readonly kind: "ok"; readonly items: readonly FreeText[] };
  readonly ended: { readonly at: Moment | null; readonly why: FreeText | null } | null;
  readonly links: readonly PrRef[];
  readonly solve: { readonly item: Item; readonly soon: boolean } | null;
  readonly video: VideoView | null;
  readonly make: MakeView | null;
  readonly pulls:
    | Waiting
    | {
        readonly kind: "ok";
        readonly unknown: boolean;
        readonly facts: PullFacts | null;
        readonly items: readonly PrView[];
      };
} & PullActing;

/** 新設: 中身を作るときの、時刻と一覧の口の値（流用しない） */
export type PullLook = {
  readonly table: PullTable;
  readonly pulls: Pulls | null;
  readonly pullsLoad: LoadKind;
  readonly changes: Changes;
  readonly video?: VideoBoard;
  readonly make?: MakeBoard;
  readonly now: number;
  readonly offset: number;
};

/** 新設: 開いた要求と、それを持つループ（流用しない: themeAt の戻りから null を除いた形） */
type Held = NonNullable<ReturnType<typeof themeAt>>;

const DONE_STATES: ReadonlySet<Theme["state"]> = new Set(["awaiting_merge", "merged", "abandoned"]);

const total = (pulls: readonly PullDetail[], of: (pull: PullDetail) => number): number =>
  pulls.reduce((sum, pull) => sum + of(pull), 0);

const CHECK_KINDS = ["running", "unknown", "passed"] as const;

/** 合否は様子と同じ値だけで決め、食い違わせない。検査の名は、やり直す前の物も混じるので、出すだけに使う */
function checksOf(pulls: readonly PullDetail[], shown: readonly Pull[]): PullFacts["checks"] {
  const states = pulls.map((pull) => shown.find((one) => one.url === pull.url)?.checks ?? "unknown");
  if (states.includes("failed")) {
    const failed = pulls.flatMap((pull) => pull.runs).filter((run) => run.state === "failed");
    return { kind: "failed", names: failed.map((run) => run.name) };
  }
  return { kind: CHECK_KINDS.find((kind) => states.includes(kind)) ?? "none" };
}

/** 一部の PR しか届いていない合計は、要求の全体の値に見えるので出さない */
function factsOf(pulls: readonly PullDetail[], theme: Theme, look: PullLook, shown: readonly Pull[]): PullFacts | null {
  if (pulls.length === 0 || pulls.length < numberedCount(theme.prs)) {
    return null;
  }
  return {
    repos: new Set(pulls.map((p) => p.repo)).size,
    files: total(pulls, (p) => p.files),
    additions: total(pulls, (p) => p.additions),
    deletions: total(pulls, (p) => p.deletions),
    opened: momentOf(Math.min(...pulls.map((p) => p.openedAt)), look.now, look.offset),
    checks: checksOf(pulls, shown),
  };
}

const prView = ({ repo, number, url, title, body }: PullDetail): PrView => ({
  repo: repoName(repo),
  number,
  url,
  title,
  body,
});

/** 完了の画面でないときに開いた中身は PR を持たないので、読み込み中にする */
function pullsOf(open: OpenDetail, theme: Theme, look: PullLook, shown: readonly Pull[]): PullView["pulls"] {
  const data = open.pulls?.data ?? null;
  if (data === null) {
    return { kind: "waiting", load: open.pulls?.load ?? "loading" };
  }
  return {
    kind: "ok",
    unknown: heardDetail(open) === null,
    facts: factsOf(data.pulls, theme, look, shown),
    items: data.pulls.map(prView),
  };
}

function whyOf({ theme }: OpenDetail): PullView["why"] {
  return theme.data === null ? { kind: "waiting", load: theme.load } : { kind: "ok", items: theme.data.why };
}

function endedOf(theme: Theme, look: PullLook): PullView["ended"] {
  if (theme.state !== "merged" && theme.state !== "abandoned") {
    return null;
  }
  return {
    at: theme.endedAt === null ? null : momentOf(theme.endedAt, look.now, look.offset),
    why: theme.state === "abandoned" ? theme.abandonedWhy : null,
  };
}

function stateOf({ loop, theme }: Held, shown: readonly Pull[], look: PullLook): PullView["state"] {
  return DONE_STATES.has(theme.state) ? pullState(theme, shown, askedOf(look, loop.repo.id)) : "going";
}

/** まとめてマージの途中の要求は、終わるまで解消の入口を出さない */
function solveOf(
  board: Board,
  item: Item,
  state: PullView["state"],
  shown: readonly Pull[],
  pulls: Pulls | null,
): PullView["solve"] {
  const key = itemKey(item);
  const inBatch = isMerging(pulls) && pulls?.merging?.items.some((one) => itemKey(one) === key) === true;
  if (state !== "conflict" || inBatch) {
    return null;
  }
  return { item, soon: solvePlan(board, item, shown).kind === "soon" };
}

function madeFor(board: Board, held: Held, open: OpenDetail, look: PullLook): MakeView | null {
  if (look.make === undefined) {
    return null;
  }
  return makeView({
    item: open.item,
    theme: held.theme,
    loops: board.loops.filter((loop) => loop.kind === "read"),
    app: look.pulls?.canMerge ?? null,
    pulls: open.pulls?.data?.pulls ?? [],
    candidates: open.theme.data?.candidates ?? [],
    video: look.video ?? NO_VIDEO,
    make: look.make,
    now: look.now,
  });
}

/** 開いている要求が無いか、見つからなければ null */
export function pullView(board: Board, scope: Scope, open: OpenDetail | null, look: PullLook): PullView | null {
  const held = open === null ? null : themeAt(board, open.item);
  if (open === null || held === null) {
    return null;
  }
  const { loop, theme } = held;
  const shown = look.table.get(itemKey(open.item)) ?? [];
  const state = stateOf(held, shown, look);
  return {
    key: itemKey(open.item),
    title: theme.title,
    place: { project: loop.project.name, loop: loopTitle(loop, look.offset) },
    list: formatRoute({ scope, view: "done", item: null }),
    progress: formatRoute({ scope, item: open.item }),
    state,
    human: theme.human,
    why: whyOf(open),
    ended: endedOf(theme, look),
    links: prRefs(loop, theme),
    solve: solveOf(board, open.item, state, shown, look.pulls),
    video: videoView({
      item: open.item,
      theme,
      app: look.pulls?.canMerge ?? null,
      pulls: open.pulls?.data?.pulls ?? [],
      video: look.video ?? NO_VIDEO,
    }),
    make: madeFor(board, held, open, look),
    pulls: pullsOf(open, theme, look, shown),
    ...pullActing(held, open, look, shown),
  };
}

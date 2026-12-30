import type { Board, FreeText, LoopBoard, Pull, Theme, ThemeConflicts } from "@/contract/loop-board.types";
import { type Moment, momentOf } from "@/domain/durations";
import { type PrRef, prRefs, repoName } from "@/domain/pr-ref";
import { ownPulls, type PullTable, pullState } from "@/domain/pulls";
import { formatRoute, type Item, type Scope } from "@/domain/route";
import { themeAt } from "@/domain/scope";
import { itemKey, RESTART, type SendingState, type SendRequest } from "@/domain/sending";
import { type SolvePlan, type Solving, solvePlan } from "@/domain/solve";
import { type FailedResult, statusOf } from "@/domain/views/drawer.view";

const MINUTE = 60_000;
const LATE_MS = 10 * MINUTE;

/** 新設: ぶつかったファイル1つのカード（流用しない） */
export type Spot = {
  readonly key: string;
  readonly name: string;
  readonly mine: readonly FreeText[];
  readonly theirs: readonly FreeText[];
};

/** 新設: PR 1つ分のカードの組。repo は組が2つ以上のときだけ（流用しない） */
export type SpotGroup = { readonly repo: string | null; readonly number: number; readonly files: readonly Spot[] };

/** 新設: コンフリクトの解消の窓の見せる形。字は ui-labels が持つ（流用しない） */
export type SolveView = {
  readonly item: Item;
  readonly plan: SolvePlan["kind"];
  readonly restart: SendRequest | null;
  readonly handed: boolean;
  readonly until: Moment | null;
  readonly late: number | null;
  readonly after: "ready" | "unapproved" | null;
  readonly base: string;
  readonly reapprove: boolean;
  readonly spots:
    | { readonly load: "reading" | "failed" }
    | {
        readonly load: "ok";
        readonly groups: readonly SpotGroup[];
        readonly more: number;
        readonly documents: number;
      };
  readonly github: readonly { readonly repo: string | null; readonly number: number; readonly href: string }[];
  readonly main: "trust" | "turn" | "github" | "close";
  readonly turnHref: string;
  readonly sending: boolean;
  readonly failed: FailedResult | null;
};

/** 新設: 窓を作るときの、画面の側の値（流用しない） */
export type SolveLook = {
  readonly table: PullTable;
  readonly sending: SendingState;
  readonly answering: boolean;
  readonly scope: Scope;
  readonly now: number;
  readonly offset: number;
};

const LOOP_SOLVES: ReadonlySet<SolvePlan["kind"]> = new Set(["soon", "resume", "working", "limited"]);

/** 任せた後の形は返りが届いた後の、ループが解消する様子だけ。止まったループで言うと待たせる */
const handedOf = ({ trust }: Solving, plan: SolvePlan["kind"], sending: boolean): boolean =>
  (trust === "waiting" || trust === "resumed") && !sending && LOOP_SOLVES.has(plan);

/** 中身が変わると Approve が外れることは、ループが解くと分かっている形でだけ知らせる */
export const warnsReapprove = (view: SolveView): boolean =>
  view.reapprove && (view.main === "trust" || view.handed || view.plan === "working" || view.plan === "limited");

/** ぶつかった所のカードは、解く物が無いときと、記録や対応待ちを先に見るときは出さない */
export const showsSpots = ({ plan }: SolveView): boolean =>
  plan !== "cleared" && plan !== "turn" && plan !== "unreadable";

const tail = (path: string, depth: number): string => path.split("/").slice(-depth).join("/");

/** フォルダは、同じ組の中で名が重なるときだけ足す */
function nameOf(path: string, all: readonly string[]): string {
  const depth = [1, 2].find((n) => all.filter((other) => tail(other, n) === tail(path, n)).length === 1);
  return depth === undefined ? path : tail(path, depth);
}

type Found = ThemeConflicts["pulls"][number];

function spotsOfPull({ number, files }: Found): readonly Spot[] {
  const paths = files.map((file) => file.path);
  return files.map(({ path, mine, theirs }) => ({
    key: JSON.stringify([number, path]),
    name: nameOf(path, paths),
    mine,
    theirs,
  }));
}

const sum = (pulls: readonly Found[], of: (pull: Found) => number): number =>
  pulls.reduce((total, pull) => total + of(pull), 0);

/** 調べられなかった PR が1つでもあれば、一部だけを全部として見せない */
function spotsOf({ conflicts }: Solving, repoOf: (number: number) => string): SolveView["spots"] {
  if (conflicts.load !== "ok") {
    return { load: conflicts.load };
  }
  const { known, pulls } = conflicts.data;
  const documents = sum(pulls, (pull) => pull.documents);
  const empty = documents + sum(pulls, (pull) => pull.files.length) === 0;
  if (empty || !known || pulls.some((pull) => !pull.known)) {
    return { load: "failed" };
  }
  const filled = pulls.filter((pull) => pull.files.length > 0);
  const groups = filled.map((pull) => ({
    repo: filled.length > 1 ? repoOf(pull.number) : null,
    number: pull.number,
    files: spotsOfPull(pull),
  }));
  return { load: "ok", groups, more: sum(pulls, (pull) => pull.more), documents };
}

function lateOf({ conflicts }: Solving, plan: SolvePlan["kind"], now: number): number | null {
  if (plan !== "soon" || conflicts.load !== "ok") {
    return null;
  }
  const moved = conflicts.data.pulls.flatMap((pull) => pull.movedAt ?? []);
  const waited = moved.length === 0 ? 0 : now - Math.max(...moved);
  return waited > LATE_MS ? Math.floor(waited / MINUTE) : null;
}

/** 様子が分からないときは、記録の番号のある PR を全部出し、GitHub で確かめられるようにする */
function githubOf(refs: readonly PrRef[], own: readonly Pull[]): SolveView["github"] {
  const found = own.filter((pull) => pull.state === "open" && pull.conflict === "found");
  const listed =
    found.length > 0
      ? found.map((pull) => ({ repo: repoName(pull.repo), number: pull.number, url: pull.url }))
      : refs.map((ref) => ({ ...ref, repo: ref.repo ?? "" }));
  const links = listed.flatMap(({ repo, number, url }) =>
    url === null ? [] : [{ repo, number, href: `${url}/conflicts` }],
  );
  return links.map((link) => ({ ...link, repo: links.length > 1 ? link.repo : null }));
}

function mainOf(plan: SolvePlan["kind"], handed: boolean, sending: boolean, answering: boolean): SolveView["main"] {
  if (sending) {
    return "trust";
  }
  if (plan === "turn" || plan === "cleared") {
    return plan === "turn" ? "turn" : "close";
  }
  if (plan === "finished" || plan === "unreadable" || (plan === "resume" && !answering)) {
    return "github";
  }
  return !handed && (plan === "soon" || plan === "resume") ? "trust" : "close";
}

function afterOf(plan: SolvePlan["kind"], theme: Theme, pulls: readonly Pull[]): SolveView["after"] {
  const state = plan === "cleared" ? pullState(theme, pulls) : null;
  return state === "ready" || state === "unapproved" ? state : null;
}

const approved = (pull: Pull): boolean => pull.approve?.needed === true && pull.approve.state === "approved";

/** 新設: 要求の記録から作る欄。読めない要求では、GitHub の値だけになる（流用しない） */
type Recorded = Pick<SolveView, "after" | "github"> & { readonly own: readonly Pull[] };

function recordedOf(
  held: { readonly loop: LoopBoard; readonly theme: Theme } | null,
  plan: SolvePlan["kind"],
  pulls: readonly Pull[],
): Recorded {
  if (held === null) {
    return { own: pulls, after: null, github: githubOf([], pulls) };
  }
  const own = ownPulls(held.theme.prs, pulls);
  return { own, after: afterOf(plan, held.theme, pulls), github: githubOf(prRefs(held.loop, held.theme), own) };
}

/** 窓を開いていなければ null。窓の外の再開の失敗まで出すと、この窓から送ったように見える */
export function solveView(board: Board, solving: Solving | null, look: SolveLook): SolveView | null {
  if (solving === null) {
    return null;
  }
  const { item } = solving;
  const pulls = look.table.get(itemKey(item)) ?? [];
  const plan = solvePlan(board, item, pulls);
  const { own, after, github } = recordedOf(themeAt(board, item), plan.kind, pulls);
  const restart = statusOf(look.sending, item.loop, [RESTART], null);
  const sending = solving.trust === "resumed" && restart.busy !== null;
  const handed = handedOf(solving, plan.kind, sending);
  const conflicted = own.find((pull) => pull.conflict === "found") ?? own[0];
  return {
    item,
    plan: plan.kind,
    restart: plan.kind === "resume" ? RESTART : null,
    handed,
    until: plan.kind === "limited" && plan.until !== null ? momentOf(plan.until, look.now, look.offset) : null,
    late: lateOf(solving, plan.kind, look.now),
    after,
    base: conflicted?.base ?? "main",
    reapprove: own.some(approved),
    spots: spotsOf(solving, (number) => repoName(own.find((pull) => pull.number === number)?.repo ?? "")),
    github,
    main: mainOf(plan.kind, handed, sending, look.answering),
    turnHref: formatRoute({ scope: look.scope, item }),
    sending,
    failed: solving.trust === "failed" ? restart.failed : null,
  };
}

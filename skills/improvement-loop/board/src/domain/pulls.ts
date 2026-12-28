import type { Board, LoopBoard, Pull, Pulls, Theme, ThemePulls } from "@/contract/loop-board.types";
import type { OpenDetail } from "@/domain/open-detail";
import type { LoadKind } from "@/domain/poll-plan";
import { itemKey, type SendingState, withAccepted } from "@/domain/sending";

/** 新設: 要求ごとの GitHub の PR。鍵は itemKey（流用しない） */
export type PullTable = ReadonlyMap<string, readonly Pull[]>;

/** 新設: PR の今の様子。記録と GitHub を合わせた1つの値（流用しない: 記録の state とは別の物） */
export type PullState =
  | "conflict"
  | "failed"
  | "merging"
  | "checking"
  | "draft"
  | "unheard"
  | "asking"
  | "waiting"
  | "unapproved"
  | "ready"
  | "merged"
  | "abandoned";

/** 終わった PR は開いた様子に戻らない。コンフリクトは、古い方の「マージできます」で隠さない */
const tells = (listed: Pull, detail: Pull): boolean =>
  listed.url === detail.url &&
  (listed.state !== "open" || (listed.conflict === "found" && detail.conflict !== "found"));

/** 一覧と中身は着く順がそろわないので、終わりとコンフリクトは一覧が先に知ればそちらを使う */
function latest(detail: Pull, listed: readonly Pull[]): Pull {
  return detail.state === "open" ? (listed.find((pull) => tells(pull, detail)) ?? detail) : detail;
}

/** 最後の読みで GitHub まで届いた中身。届かなかった回に残してある物は古いので null */
export const heardDetail = (open: OpenDetail | null): ThemePulls | null =>
  open?.pulls?.load === "ok" ? open.pulls.data : null;

/** 開いている要求は詳しい口の値に替え、行と中身をそろえる。中身が GitHub まで届いていなければ替えない */
export function pullTable(pulls: Pulls | null, open: OpenDetail | null): PullTable {
  const table = new Map<string, Pull[]>();
  for (const pull of pulls?.pulls ?? []) {
    const key = itemKey(pull);
    table.set(key, [...(table.get(key) ?? []), pull]);
  }
  const detailed = heardDetail(open)?.pulls ?? [];
  if (open !== null && detailed.length > 0) {
    const key = itemKey(open.item);
    const listed = table.get(key) ?? [];
    table.set(
      key,
      detailed.map((pull) => latest(pull, listed)),
    );
  }
  return table;
}

const unsurePull = <T extends Pull>(pull: T): T =>
  pull.state === "open" && pull.conflict === "none"
    ? { ...pull, conflict: "unknown", blocked: pull.blocked === "" ? "unknown" : pull.blocked }
    : pull;

/** 一覧が届かない間も持ち続けると「マージできます」が残る。配る側が GitHub に聞けないときと同じ決まり */
export const unsure = (pulls: Pulls | null): Pulls | null =>
  pulls === null ? null : { ...pulls, pulls: pulls.pulls.map(unsurePull) };

type ThemePr = Theme["prs"][number];

/** 番号が重なるのは別のリポジトリの PR なので URL も照らす。重ならなければ番号だけ（改名に耐える） */
function pullOf(prs: readonly ThemePr[], pr: ThemePr, pulls: readonly Pull[]): Pull | undefined {
  const shared = prs.filter((other) => other.number === pr.number).length > 1;
  return pulls.find((pull) => pull.number === pr.number && (!shared || pull.url === pr.url));
}

/** 記録の PR のうち、GitHub の様子があるもの。並びは記録の順 */
export const ownPulls = (prs: readonly ThemePr[], pulls: readonly Pull[]): readonly Pull[] =>
  prs.flatMap((pr) => pullOf(prs, pr, pulls) ?? []);

export const numberedCount = (prs: readonly ThemePr[]): number => prs.filter((pr) => pr.number !== null).length;

/** 番号のある PR が全部 GitHub で終わっていれば、その PR。1つでも終わっていなければ null */
function endedPulls(prs: readonly ThemePr[], pulls: readonly Pull[]): readonly Pull[] | null {
  const ended = ownPulls(prs, pulls).filter((pull) => pull.state !== "open");
  return ended.length > 0 && ended.length === numberedCount(prs) ? ended : null;
}

function settledTheme(theme: Theme, pulls: readonly Pull[]): Theme {
  const ended = theme.state === "awaiting_merge" ? endedPulls(theme.prs, pulls) : null;
  if (ended === null) {
    return theme;
  }
  const times = ended.flatMap((p) => (p.endedAt === null ? [] : [p.endedAt]));
  return {
    ...theme,
    state: ended.every((p) => p.state === "merged") ? "merged" : "abandoned",
    endedAt: times.length === 0 ? null : Math.max(...times),
  };
}

function settledLoop(loop: LoopBoard, table: PullTable): LoopBoard {
  const themes = loop.themes.map((t) => settledTheme(t, table.get(itemKey({ loop: loop.key, lane: t.lane })) ?? []));
  return themes.every((theme, i) => theme === loop.themes[i]) ? loop : { ...loop, themes };
}

/** GitHub でマージ・close が済んだ要求は、記録が追いつくより先に終わらせて見せる */
export function settled(board: Board, table: PullTable): Board {
  const loops = board.loops.map((loop) => (loop.kind === "read" ? settledLoop(loop, table) : loop));
  return loops.every((loop, i) => loop === board.loops[i]) ? board : { ...board, loops };
}

/** 描く前に重ねる順は、送った操作が先、GitHub の様子が後 */
export function shownBoard(
  board: Board,
  accepted: SendingState["accepted"],
  pulls: Pulls | null,
  open: OpenDetail | null,
): Board {
  return settled(withAccepted(board, accepted), pullTable(pulls, open));
}

const URGENCY: readonly PullState[] = [
  "conflict",
  "failed",
  "merging",
  "checking",
  "draft",
  "unheard",
  "asking",
  "waiting",
  "unapproved",
  "ready",
];

/** 新設: PR の様子を GitHub に聞けたか。yet は1度も返事が無い間（流用しない: LoadKind は画面全体の読み） */
export type Asked = "yet" | "failed" | "heard";

/** 読み直しの間は前の値のまま。GitHub でないリポジトリは、待っても届かない */
export function askedOf(
  { pulls, pullsLoad }: { readonly pulls: Pulls | null; readonly pullsLoad: LoadKind },
  repoId: string,
): Asked {
  if (pullsLoad === "loading") {
    return "yet";
  }
  const lost = pullsLoad !== "ok" || pulls?.unknown.includes(repoId) === true || repoId.startsWith("local:");
  return lost ? "failed" : "heard";
}

/** GitHub に聞けていない PR は記録の値だけで決める。アプリの値は、blocked が空のときだけ ready になる */
function openState(pr: ThemePr, pull: Pull | undefined, asked: Asked): PullState {
  const uncounted = pull === undefined || pull.conflict === "unknown";
  const rows: readonly (readonly [boolean, PullState])[] = [
    [pull?.blocked === "", "ready"],
    [pull !== undefined && pull.state !== "open", "waiting"],
    [pull?.blocked === "busy", "merging"],
    [pull?.conflict === "found", "conflict"],
    [pull?.checks === "failed" || pr.checks === "failed", "failed"],
    [pr.checks === "merging", "merging"],
    [pull?.checks === "running", "checking"],
    [pull === undefined ? pr.state === "draft" : pull.draft, "draft"],
    [pr.number === null, "waiting"],
    [pull?.checks === "unknown" || (asked === "failed" && uncounted), "unheard"],
    [uncounted, "asking"],
    [pull?.approve?.needed === true && pull.approve.state !== "approved", "unapproved"],
    [pull?.approve !== null, "waiting"],
  ];
  return rows.find(([hit]) => hit)?.[1] ?? "ready";
}

export function pullState(theme: Theme, pulls: readonly Pull[], asked: Asked = "heard"): PullState {
  if (theme.state === "merged" || theme.state === "abandoned") {
    return theme.state;
  }
  const states = theme.prs.map((pr) => openState(pr, pullOf(theme.prs, pr, pulls), asked));
  return URGENCY.find((state) => states.includes(state)) ?? "waiting";
}

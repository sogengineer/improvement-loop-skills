import type { ThemeDetail, ThemePulls } from "@/contract/loop-board.types";
import type { DetailFetch, ItemDetail, LoadKind, PullFetch } from "@/domain/poll-plan";
import { type Item, ROUND_LANE } from "@/domain/route";
import { itemKey } from "@/domain/sending";

/** 新設: 取りに行く中身1つの、最後の読みの様子と、最後に読めた値（流用しない） */
export type Loaded<T> = { readonly load: LoadKind; readonly data: T | null };

/** 新設: 開いている要求の中身。board と違い、別の要求へ移ると捨てる。pulls は完了の画面だけ（流用しない） */
export type OpenDetail = {
  readonly item: Item;
  readonly theme: Loaded<ThemeDetail>;
  readonly pulls: Loaded<ThemePulls> | null;
};

const LOADING = { load: "loading", data: null } as const;

/** 周の対応待ちには中身が無いので、口を呼ばないためにも null にする */
export function openDetail(item: Item | null, done: boolean): OpenDetail | null {
  return item === null || item.lane === ROUND_LANE ? null : { item, theme: LOADING, pulls: done ? LOADING : null };
}

/** 中身を取り直すきっかけの鍵。要求と、完了の画面かどうか */
export function detailKey(open: OpenDetail | null): string | null {
  return open === null ? null : JSON.stringify([itemKey(open.item), open.pulls !== null]);
}

/** 鍵が同じなら前の物をそのまま返し、要求が同じなら読めた中身を持ち越す */
export function reopened(prev: OpenDetail | null, item: Item | null, done: boolean): OpenDetail | null {
  const next = openDetail(item, done);
  if (prev === null || next === null || itemKey(prev.item) !== itemKey(next.item)) {
    return next;
  }
  return detailKey(prev) === detailKey(next) ? prev : { ...prev, pulls: next.pulls };
}

/** 通信が届かない回は前の中身を残し、版や形が違えば古い中身を見せない */
function merged<T>(before: Loaded<T>, fetched: { readonly kind: LoadKind }, data: T | null): Loaded<T> {
  if (fetched.kind === "ok") {
    return { load: "ok", data };
  }
  if (fetched.kind === "failed") {
    return before.load === "failed" ? before : { load: "failed", data: before.data };
  }
  return { load: fetched.kind, data: null };
}

const themed = (before: Loaded<ThemeDetail>, fetched: DetailFetch | null): Loaded<ThemeDetail> =>
  fetched === null ? before : merged(before, fetched, fetched.kind === "ok" ? fetched.detail : null);

/** 配る側の控えは、書いた後や起動し直した後に消える。減った答えで替えると、読んでいる本文が消える */
const fuller = (before: ThemePulls | null, answer: ThemePulls): ThemePulls =>
  before !== null && before.pulls.length > answer.pulls.length ? before : answer;

/** GitHub まで届かない答えも、通信が届かない回と同じにする。様子に使ってよいのは ok の中身だけ */
function pulled(before: Loaded<ThemePulls> | null, fetched: PullFetch | null): Loaded<ThemePulls> | null {
  if (before === null || fetched === null) {
    return before;
  }
  if (fetched.kind !== "ok") {
    return merged(before, fetched, null);
  }
  const { pulls } = fetched;
  const heard = pulls.unknown.length === 0;
  return heard ? { load: "ok", data: pulls } : { load: "failed", data: fuller(before.data, pulls) };
}

/** 別の要求の物は捨てる。何も変わらなければ同じ物を返す */
export function withDetail(open: OpenDetail | null, detail: ItemDetail | null): OpenDetail | null {
  if (open === null || detail === null || itemKey(detail.item) !== itemKey(open.item)) {
    return open;
  }
  const theme = themed(open.theme, detail.theme);
  const pulls = pulled(open.pulls, detail.pulls);
  return theme === open.theme && pulls === open.pulls ? open : { item: open.item, theme, pulls };
}

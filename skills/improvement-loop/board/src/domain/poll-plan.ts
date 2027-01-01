import type {
  ParsedBoard,
  ParsedConflicts,
  ParsedDetail,
  ParsedMake,
  ParsedPulls,
  ParsedThemePulls,
  ParsedVideoJobs,
} from "@/contract/loop-board.types";
import type { Item } from "@/domain/route";

/** 新設: board.json を取りに行った結果。形の確かめの結果に、通信の失敗を足したもの（流用しない） */
export type BoardFetch = ParsedBoard | { readonly kind: "failed" };

/** 新設: データの様子。読み込み中か、取りに行った結果の種類（流用しない） */
export type LoadKind = "loading" | BoardFetch["kind"];

/** 新設: theme.json を取りに行った結果。形の確かめの結果に、通信の失敗を足したもの（流用しない） */
export type DetailFetch = ParsedDetail | { readonly kind: "failed" };

/** 新設: pulls.json を取りに行った結果（流用しない: 中身の形が違う） */
export type PullsFetch = ParsedPulls | { readonly kind: "failed" };

/** 新設: pull.json を取りに行った結果（流用しない: 中身の形が違う） */
export type PullFetch = ParsedThemePulls | { readonly kind: "failed" };

/** 新設: video.json を取りに行った結果（流用しない: 中身の形が違う） */
export type VideoFetch = ParsedVideoJobs | { readonly kind: "failed" };

/** 新設: make.json を取りに行った結果（流用しない: 中身の形が違う） */
export type MakeFetch = ParsedMake | { readonly kind: "failed" };

/** 新設: conflict.json を取りに行った結果（流用しない: 中身の形が違う） */
export type ConflictsFetch = ParsedConflicts | { readonly kind: "failed" };

/** 新設: どの要求の中身か。取る間に別の要求へ移ることがある。null はこの読みで聞いていない（流用しない） */
export type ItemDetail = { readonly item: Item; readonly theme: DetailFetch | null; readonly pulls: PullFetch | null };

/** 新設: 1回の取りに行きの結果。板と theme を一緒に入れ、カードと道が食い違わないようにする（流用しない） */
export type PollOutcome = { readonly fetched: BoardFetch; readonly detail: ItemDetail | null };

/** 通信が失敗した回だけ数え、取れたら 0 に戻す（間合いを延ばす元） */
export function failuresAfter(failures: number, outcome: PollOutcome): number {
  return outcome.fetched.kind === "failed" ? failures + 1 : 0;
}

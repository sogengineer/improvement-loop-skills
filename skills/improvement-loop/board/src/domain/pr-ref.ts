import type { LoopBoard, Theme } from "@/contract/loop-board.types";

/** 新設: 記録の PR 1つを、画面が呼ぶ形にした物。repo は要求の PR がまたがるときだけ（流用しない） */
export type PrRef = { readonly repo: string | null; readonly number: number; readonly url: string | null };

export const repoName = (repo: string): string => repo.slice(repo.lastIndexOf("/") + 1);

/** 記録の PR はリポジトリの欄を持たないので、URL から読む。読めなければループのリポジトリ */
const repoOf = (url: string | null, own: string): string => /\/([^/]+)\/pull\/\d+/.exec(url ?? "")?.[1] ?? own;

export function prRefs(loop: LoopBoard, theme: Theme): readonly PrRef[] {
  const prs = theme.prs.flatMap((pr) =>
    pr.number === null ? [] : [{ repo: repoOf(pr.url, repoName(loop.repo.id)), number: pr.number, url: pr.url }],
  );
  const spans = new Set(prs.map((pr) => pr.repo)).size > 1;
  return prs.map((pr) => ({ ...pr, repo: spans ? pr.repo : null }));
}

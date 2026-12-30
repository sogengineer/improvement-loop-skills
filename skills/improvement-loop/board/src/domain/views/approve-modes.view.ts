import type { ApproveMode, Board } from "@/contract/loop-board.types";
import { type Change, type ChangeFailure, type Changes, modeKey } from "@/domain/changes";
import { newestFirst, projectHeads } from "@/domain/scope";

/** 新設: 設定の窓のリポジトリ1つ（流用しない） */
export type ApproveRepo = {
  readonly id: string;
  readonly mode: ApproveMode;
  readonly sending: boolean;
  readonly failed: ChangeFailure | null;
};

/** 新設: 設定の窓のプロジェクト1つ分（流用しない: 左の一覧はループを並べる） */
export type ApproveProject = {
  readonly id: string;
  readonly name: string;
  readonly repos: readonly ApproveRepo[];
};

export const modeChange = ({ id }: ApproveRepo, value: string): Change => ({
  kind: "mode",
  repo: id,
  approve: value === "required" ? "required" : "optional",
});

function repoOf(id: string, mode: ApproveMode, changes: Changes): ApproveRepo {
  const changing = changes[modeKey(id)];
  return {
    id,
    mode,
    sending: changing?.kind === "sending",
    failed: changing?.kind === "failed" ? changing.result : null,
  };
}

/** 並びは左の一覧と同じ。同じリポジトリは最初の1か所だけで、GitHub に無い物は決める相手が無いので出さない */
export function approveProjects(board: Board, changes: Changes): readonly ApproveProject[] {
  const seen = new Set<string>();
  const projects = projectHeads(board).map(({ project }) => {
    const own = newestFirst(board.loops.filter((loop) => loop.project.id === project.id));
    const repos = own.flatMap(({ repo, approve }) => {
      if (repo.id.startsWith("local:") || seen.has(repo.id)) {
        return [];
      }
      seen.add(repo.id);
      return [repoOf(repo.id, approve, changes)];
    });
    return { id: project.id, name: project.name, repos };
  });
  return projects.filter((project) => project.repos.length > 0);
}

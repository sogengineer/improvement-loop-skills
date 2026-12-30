import type { ReactNode } from "react";
import type { ScreenState } from "@/application/screen-state";
import type { Board } from "@/contract/loop-board.types";
import { pullTable } from "@/domain/pulls";
import { formatRoute } from "@/domain/route";
import { doneView } from "@/domain/views/done.view";
import { pullView } from "@/domain/views/pull.view";
import { DoneList, type DoneMoves } from "@/interface/parts/DoneList";
import { PullPane } from "@/interface/parts/PullPane";

/** 一覧と中身を両方 DOM に置き、狭い幅では CSS が片方を箱ごと消す。消えた側は Tab にも読み上げにも入らない */
export function DoneScreen({
  board,
  state,
  now,
  offset,
  moves,
}: {
  readonly board: Board;
  readonly state: ScreenState;
  readonly now: number;
  readonly offset: number;
  readonly moves: DoneMoves;
}): ReactNode {
  const { route, detail, pulls, pullsLoad, query, filter, unfolded, picked, closedNote, changes, video } = state;
  const { scope, item } = route;
  const look = { pulls, pullsLoad, query, filter, unfolded, picked, closedNote, open: detail, now, offset };
  const view = pullView(board, scope, detail, {
    table: pullTable(pulls, detail),
    pulls,
    pullsLoad,
    changes,
    video,
    now,
    offset,
  });
  const listed = doneView(board, scope, look);
  return (
    <div className="lb-done" data-show={item === null ? "list" : "item"}>
      <DoneList view={listed} query={query} filter={filter} moves={moves} />
      {(view !== null || item !== null) && (
        <PullPane
          view={view}
          list={formatRoute({ scope, view: "done", item: null })}
          picking={listed.picks.length > 0}
          onChange={moves.onChange}
          onAsk={moves.onAsk}
          onSolve={moves.onSolve}
          onVideo={moves.onVideo}
          onVideoScreen={moves.onVideoScreen}
        />
      )}
    </div>
  );
}

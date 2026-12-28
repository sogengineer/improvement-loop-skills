import type { BoardSource } from "@/application/ports/board-source.port";
import type { ChangeSink } from "@/application/ports/change-sink.port";
import type { Clock } from "@/application/ports/clock.port";
import type { ScreenAction } from "@/application/screen-state";
import { boardAgain, type Reads, readPull, readPulls } from "@/application/use-cases/poll-board.use-case";
import { sendOnce } from "@/application/use-cases/send-once.use-case";
import type { ChangeResult } from "@/contract/loop-board.types";
import { type Change, changeKey } from "@/domain/changes";
import type { OpenDetail } from "@/domain/open-detail";

/** 新設: 書く操作の手順が使う口と、読みの順番（流用しない: 答えを送る手順は PR を読み直さない） */
export type ChangeDeps = {
  readonly sink: ChangeSink;
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly reads: Reads;
  readonly opened: () => OpenDetail | null;
};

type Dispatch = (action: ScreenAction) => void;

async function detailAgain({ source, reads, opened }: ChangeDeps, dispatch: Dispatch): Promise<void> {
  const detail = await readPull(source, opened(), reads.pull);
  if (detail !== null) {
    dispatch({ type: "detailed", detail });
  }
}

async function listAgain({ source, reads }: ChangeDeps, dispatch: Dispatch): Promise<void> {
  const fetched = await readPulls(source, reads.pulls);
  if (fetched !== null) {
    dispatch({ type: "pulled", fetched });
  }
}

/** 応答が無ければ読まない。書く前に始めた読みは、書く前の様子を持って遅れて届くので捨てる */
async function reread(deps: ChangeDeps, dispatch: Dispatch, result: ChangeResult): Promise<void> {
  if (result !== "unreachable") {
    for (const read of Object.values(deps.reads)) {
      read.expire();
    }
    await Promise.allSettled([boardAgain(deps, dispatch), detailAgain(deps, dispatch), listAgain(deps, dispatch)]);
  }
}

export function changePulls(deps: ChangeDeps, inFlight: Set<string>, dispatch: Dispatch, change: Change): void {
  sendOnce<ChangeResult>(inFlight, {
    key: changeKey(change),
    sent: () => {
      dispatch({ type: "changeSent", change });
    },
    send: () => deps.sink.send(change),
    reread: (result) => reread(deps, dispatch, result),
    replied: (result) => {
      dispatch({ type: "changeReplied", change, result });
    },
  });
}

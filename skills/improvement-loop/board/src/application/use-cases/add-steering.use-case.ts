import type { SteerSink } from "@/application/ports/steer-sink.port";
import type { ScreenAction } from "@/application/screen-state";
import { boardAgain, type ReadDeps } from "@/application/use-cases/poll-board.use-case";
import { sendOnce } from "@/application/use-cases/send-once.use-case";
import type { SteerResult } from "@/contract/loop-board.types";
import { type Addition, additionKey } from "@/domain/steering";

/** 新設: 追加の指定を送る手順が使う口（流用しない: PR は読み直さない） */
export type AddDeps = ReadDeps & { readonly sink: SteerSink };

/** 応答が無ければ読み直せないので読まない */
async function reread(deps: AddDeps, dispatch: (action: ScreenAction) => void, result: SteerResult): Promise<void> {
  if (result !== "unreachable") {
    await boardAgain(deps, dispatch);
  }
}

export function addSteering(
  deps: AddDeps,
  inFlight: Set<string>,
  dispatch: (action: ScreenAction) => void,
  addition: Addition,
): void {
  sendOnce<SteerResult>(inFlight, {
    key: additionKey(addition),
    sent: () => {
      dispatch({ type: "addSent", addition });
    },
    send: () => deps.sink.add(addition),
    reread: (result) => reread(deps, dispatch, result),
    replied: (result) => {
      dispatch({ type: "addReplied", addition, result });
    },
  });
}

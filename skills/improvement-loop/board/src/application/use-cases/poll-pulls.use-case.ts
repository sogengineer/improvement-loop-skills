import type { BoardSource } from "@/application/ports/board-source.port";
import type { Clock } from "@/application/ports/clock.port";
import { type Reads, readPull, readPulls } from "@/application/use-cases/poll-board.use-case";
import type { OpenDetail } from "@/domain/open-detail";
import { type PullsRead, pullsDue } from "@/domain/poll-delay";
import type { ItemDetail, PullsFetch } from "@/domain/poll-plan";

/** 新設: PR の様子を回す手順に渡すもの。board の読みと分け、gh の待ちで最初の表示を止めない（流用しない） */
export type PullDeps = {
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly view: () => PullsRead["view"];
  readonly visible: () => boolean;
  readonly opened: () => OpenDetail | null;
  readonly reads: Reads;
  readonly merging: () => boolean;
  readonly report: (fetched: PullsFetch) => void;
  readonly detailed: (detail: ItemDetail) => void;
  readonly stopped: () => boolean;
};

/** 一覧と開いている要求の PR を同時に始め、着いた方から入れる */
async function readBoth({ source, opened, reads, report, detailed }: PullDeps): Promise<void> {
  await Promise.all([
    readPulls(source, reads.pulls).then((fetched) => {
      if (fetched !== null) {
        report(fetched);
      }
    }),
    readPull(source, opened(), reads.pull).then((detail) => {
      if (detail !== null) {
        detailed(detail);
      }
    }),
  ]);
}

/** まとめてマージの間は、間合いを待たずに毎回読む */
const readNow = (deps: PullDeps, last: PullsRead | null, hurried: boolean, shown: PullsRead["view"]): boolean =>
  deps.visible() && (hurried || pullsDue(last, deps.clock.now(), shown));

/** 前の読みが終わるまで次を始めず、隠れた画面では聞かない。まとめてマージの直後にも1回読み直す */
export async function runPulls(deps: PullDeps): Promise<void> {
  let last: PullsRead | null = null;
  let merged = false;
  while (!deps.stopped()) {
    const shown = deps.view();
    const merging = deps.merging();
    if (readNow(deps, last, merging || merged, shown)) {
      await readBoth(deps);
      last = { at: deps.clock.now(), view: shown };
      merged = merging;
    }
    await deps.clock.wait(1000);
  }
}

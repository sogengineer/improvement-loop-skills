import type { ReactNode } from "react";
import type { SteerView } from "@/domain/views/steer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { SteerForm, type SteerMoves } from "@/interface/parts/SteerForm";
import { SteerNow, SteerNowFold } from "@/interface/parts/SteerNow";
import { SteerTarget } from "@/interface/parts/SteerTarget";
import { TalkBox, type TalkMoves } from "@/interface/parts/TalkBox";
import { TalkLog } from "@/interface/parts/TalkLog";

/** 新設: 追加の指定の画面が受ける操作（流用しない: 下書きと会話の操作を合わせた組） */
export type SteerScreenMoves = SteerMoves & TalkMoves;

/** 読む順は宛先・下書き・いま。広い幅では CSS が左の列に宛先といまを並べる */
export function SteerScreen({
  view,
  answering,
  moves,
}: {
  readonly view: SteerView;
  readonly answering: boolean;
  readonly moves: SteerScreenMoves;
}): ReactNode {
  const { STEER } = useCopy();
  if (!answering) {
    return <p className="lb-steer-closed">{STEER.browseOnly}</p>;
  }
  const { now, target, talk } = view;
  if (talk !== null) {
    return (
      <div className="lb-steer lb-steer-talks">
        <div className="lb-talk">
          {now !== null && target !== null && (
            <SteerNowFold key={view.key} now={now} target={target} place={view.place} />
          )}
          <TalkLog key={`log ${view.key}`} talk={talk} onDraftSeen={moves.onDraftSeen} />
          <TalkBox view={view} talk={talk} moves={moves} />
        </div>
        <SteerForm view={view} moves={moves} />
      </div>
    );
  }
  return (
    <div className="lb-steer">
      <section className="lb-steer-target" aria-label={STEER.target}>
        <SteerTarget view={view} onTarget={moves.onTarget} />
      </section>
      <SteerForm view={view} moves={moves} />
      {now !== null && target !== null && <SteerNow key={view.key} now={now} target={target} />}
    </div>
  );
}

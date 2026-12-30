import { Button } from "@astryxdesign/core/Button";
import { ChatComposer, ChatComposerInput } from "@astryxdesign/core/Chat";
import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { isImeKeyEvent } from "@astryxdesign/core/utils";
import type { ReactNode } from "react";
import type { TalkAsk } from "@/domain/talk";
import type { SteerView } from "@/domain/views/steer.view";
import type { TalkView } from "@/domain/views/talk.view";
import { useCopy } from "@/interface/app/CopyContext";
import type { Copy } from "@/interface/copy/ui-copy";
import { FAILED_ICON, SEND_ICON } from "@/interface/copy/ui-icons";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";
import type { SteerMoves } from "@/interface/parts/SteerForm";
import { SteerTarget } from "@/interface/parts/SteerTarget";

/** 新設: 会話の画面から出る操作の組（流用しない: SteerMoves は下書きの操作） */
export type TalkMoves = {
  readonly onTalkTyped: (key: string, input: string) => void;
  readonly onTalkSent: (ask: TalkAsk) => void;
  readonly onTalkStopped: (key: string) => void;
  readonly onDraftSwapped: (key: string) => void;
  readonly onTalkRenewed: (key: string) => void;
  readonly onDraftSeen: () => void;
};

type BoxProps = {
  readonly view: SteerView;
  readonly talk: TalkView;
  readonly moves: Pick<SteerMoves, "onTarget"> & TalkMoves;
};

const MAX_ROWS = 6;

/** 送ると「やめる」に替わる。key で別の物にしないと、続けて押したときに送った物を止めてしまう */
function Act({ view, talk, moves }: BoxProps): ReactNode {
  const { TALK } = useCopy();
  const { ask, waiting } = talk;
  return waiting ? (
    <Button
      key="stop"
      className="lb-outline"
      size="lg"
      label={TALK.stop}
      onClick={() => {
        moves.onTalkStopped(view.key);
      }}
    />
  ) : (
    <IconButton
      key="send"
      className="lb-talk-send"
      variant="primary"
      size="lg"
      label={TALK.send}
      icon={<Icon icon={SEND_ICON} size="md" />}
      isDisabled={ask === null}
      onClick={() => {
        if (ask !== null) {
          moves.onTalkSent(ask);
        }
      }}
    />
  );
}

/** 部品は Enter で、送れたかを見ずに自分の字を消す。送れない間は Enter を渡さない */
function Input({ view, talk, moves }: BoxProps): ReactNode {
  const { TALK } = useCopy();
  return (
    <ChatComposerInput
      label={TALK.input}
      placeholder={TALK.placeholder}
      value={talk.input}
      isDisabled={talk.waiting || talk.closed}
      pasteAsToken={false}
      hasHistory={false}
      maxRows={MAX_ROWS}
      onChange={(input) => {
        moves.onTalkTyped(view.key, input);
      }}
      onKeyDown={(event) => {
        if (event.key === "Enter" && !event.shiftKey && !isImeKeyEvent(event.nativeEvent) && talk.ask === null) {
          event.preventDefault();
        }
      }}
    />
  );
}

const limitText = ({ full, over, renews }: TalkView, { TALK, overText }: Copy): string | null => {
  if (full) {
    return TALK.full;
  }
  return over > 0 ? overText(over, renews) : null;
};

/** 読み上げられるように、字数の知らせの箱は中身が無い間も置いておく */
function Notes({ talk }: Pick<BoxProps, "talk">): ReactNode {
  const copy = useCopy();
  const { LOST, TALK } = copy;
  const { lost } = talk;
  return (
    <>
      <div className="lb-steer-note" role="status">
        {limitText(talk, copy)}
      </div>
      {lost !== null && (
        <div className="lb-steer-note" role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {LOST[lost.result]}
            {lost.why !== null && (
              <span className="lb-talk-why">
                {TALK.why}
                <Prose text={lost.why} display="inline" />
              </span>
            )}
          </StatusMark>
        </div>
      )}
      <p className="lb-sup">{TALK.hint}</p>
    </>
  );
}

/** 会話の入力欄。止めるのは中の欄だけ。部品ごと止めると「やめる」まで押せなくなる */
export function TalkBox({ view, talk, moves }: BoxProps): ReactNode {
  const { TALK } = useCopy();
  return (
    <div className="lb-talk-foot">
      <ChatComposer
        className="lb-talk-box"
        density="compact"
        elevation="none"
        value={talk.input}
        onChange={(input) => {
          moves.onTalkTyped(view.key, input);
        }}
        onSubmit={() => {
          if (talk.ask !== null) {
            moves.onTalkSent(talk.ask);
          }
        }}
        input={
          <>
            <div className="lb-talk-target">
              <SteerTarget view={view} onTarget={moves.onTarget} />
            </div>
            <Input view={view} talk={talk} moves={moves} />
          </>
        }
        footerActions={
          talk.renews && (
            <Button
              variant="ghost"
              size="lg"
              label={TALK.renew}
              isDisabled={view.frozen}
              onClick={() => {
                moves.onTalkRenewed(view.key);
              }}
            />
          )
        }
        sendButton={<Act view={view} talk={talk} moves={moves} />}
      />
      <Notes talk={talk} />
    </div>
  );
}

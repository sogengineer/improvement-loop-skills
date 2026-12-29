import { Button } from "@astryxdesign/core/Button";
import { ChatMessage, ChatMessageBubble, ChatMessageList } from "@astryxdesign/core/Chat";
import { VisuallyHidden } from "@astryxdesign/core/VisuallyHidden";
import type { ReactNode } from "react";
import type { TalkView } from "@/domain/views/talk.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

/** 名を渡さないと、部品が英語の sender を読み上げる */
function Line({ from, children }: { readonly from: "human" | "ai"; readonly children: ReactNode }): ReactNode {
  const { TALK } = useCopy();
  const human = from === "human";
  return (
    <ChatMessage sender={human ? "user" : "assistant"} name={<VisuallyHidden>{TALK[from]}</VisuallyHidden>}>
      <ChatMessageBubble variant={human ? "filled" : "ghost"}>
        <span className="lb-talk-text">{children}</span>
      </ChatMessageBubble>
    </ChatMessage>
  );
}

/** 最後の文が見える所に居る動きは CSS だけで作る。外の2つの箱は、逆向きの並びと上への寄せに要る */
export function TalkLog({
  talk,
  onDraftSeen,
}: {
  readonly talk: TalkView;
  readonly onDraftSeen: () => void;
}): ReactNode {
  const { OPENINGS, TALK } = useCopy();
  return (
    <div className="lb-talk-scroll">
      <div className="lb-talk-lines">
        <ChatMessageList className="lb-talk-log" align="top" density="compact" gap={3} aria-label={TALK.log}>
          <Line from="ai">{OPENINGS[talk.opening]}</Line>
          {talk.lines.map(({ id, from, text }) => (
            <Line key={id} from={from}>
              <Prose text={text} />
            </Line>
          ))}
          {talk.waiting && <p className="lb-talk-extra lb-sup">{TALK.waiting}</p>}
          {talk.mended && !talk.waiting && (
            <div className="lb-talk-extra lb-talk-seen">
              <Button className="lb-outline" size="lg" label={TALK.seen} onClick={onDraftSeen} />
            </div>
          )}
        </ChatMessageList>
      </div>
    </div>
  );
}

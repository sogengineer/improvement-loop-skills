import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import type { SendRequest } from "@/domain/sending";
import type { AttentionView } from "@/domain/views/attention.view";
import type { SendStatus } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";
import { SendNote } from "@/interface/parts/SendNote";

/** 新設: 「ループを再開する」の様子と押したときの動き。loop は、どのループかを添えるときの名（流用しない） */
export type Resume = { readonly status: SendStatus; readonly loop: string | null; readonly onResume: () => void };

function ResumePart({ resume, primary }: { readonly resume: Resume; readonly primary: boolean }): ReactNode {
  const { UI } = useCopy();
  const sending = resume.status.busy !== null;
  return (
    <div className="lb-attention-resume">
      {resume.loop !== null && <span>{resume.loop}</span>}
      <SendNote sending={sending ? UI.sending : null} failed={resume.status.failed} />
      <Button
        {...(primary ? {} : { className: "lb-outline" })}
        variant={primary ? "primary" : "secondary"}
        size="lg"
        label={UI.resume}
        isLoading={sending}
        onClick={resume.onResume}
      />
    </div>
  );
}

/** あなたの対応待ちの行。再開しか無いときは、再開を主のボタンにする */
export function AttentionBar({
  view,
  named,
  status,
  onResume,
}: {
  readonly view: AttentionView;
  readonly named: boolean;
  readonly status: SendStatus | null;
  readonly onResume: (loop: string, request: SendRequest) => void;
}): ReactNode {
  const { attentionText, loopTitleText, UI } = useCopy();
  const { count, first, resume } = view;
  return (
    <section className="lb-attention" aria-label={UI.turns}>
      <p className="lb-attention-count">{attentionText(count)}</p>
      {first !== null && (
        <div className="lb-attention-title">
          <Prose text={first.title} />
        </div>
      )}
      {resume !== null && status !== null && (
        <ResumePart
          primary={first === null}
          resume={{
            status,
            loop: named ? loopTitleText(resume.title) : null,
            onResume: () => {
              onResume(resume.loop, resume.request);
            },
          }}
        />
      )}
      {first !== null && <Button className="lb-outline lb-answer" size="lg" label={UI.openTurn} href={first.href} />}
    </section>
  );
}

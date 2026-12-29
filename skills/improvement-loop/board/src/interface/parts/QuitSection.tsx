import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import type { FreeText } from "@/contract/free-text";
import type { SendStatus } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { ConfirmDialog } from "@/interface/parts/ConfirmDialog";
import { Prose } from "@/interface/parts/Prose";
import { SendNote } from "@/interface/parts/SendNote";

/** 閉じる操作は元に戻せないので、必ず確認の窓を通す */
export function QuitSection({
  quit,
  title,
  status,
  confirming,
  onConfirm,
  onAbandon,
}: {
  readonly quit: "theme" | "merge" | "none";
  readonly title: FreeText | null;
  readonly status: SendStatus;
  readonly confirming: boolean;
  readonly onConfirm: (open: boolean) => void;
  readonly onAbandon: () => void;
}): ReactNode {
  const { QUIT_WORDS, UI } = useCopy();
  if (quit === "none") {
    return null;
  }
  const words = QUIT_WORDS[quit];
  const abandoning = status.busy === "abandon";
  return (
    <div className="lb-sec">
      <h3>{UI.quitHead}</h3>
      <p>{words.note}</p>
      <div className="lb-end">
        <Button
          className="lb-danger"
          size="lg"
          label={words.button}
          isLoading={abandoning}
          isDisabled={status.busy !== null}
          onClick={() => {
            onConfirm(true);
          }}
        />
        <SendNote sending={abandoning ? UI.sending : null} failed={status.failed} />
      </div>
      <ConfirmDialog
        isOpen={confirming}
        onOpenChange={onConfirm}
        title={words.title}
        keep={UI.keep}
        act={words.button}
        onAct={onAbandon}
      >
        {words.open}
        <Prose text={title} display="inline" />
        {words.close}
      </ConfirmDialog>
    </div>
  );
}

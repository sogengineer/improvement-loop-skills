import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import { type Addition, additionKey, type QueuedRequest, type SteeringState } from "@/domain/steering";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";
import { keepFocus } from "@/interface/parts/ThemeDrawer";

type AskProps = {
  readonly queued: QueuedRequest;
  readonly adding: SteeringState["adds"][string] | undefined;
  readonly onClose: () => void;
  readonly onAct: () => void;
};

/** もう無い要求では「取り消す」が消えるので、残るボタンを作り直して焦点を受ける */
function Ask({ queued, adding, onClose, onAct }: AskProps): ReactNode {
  const { STEER, steerFailureText, UI } = useCopy();
  const sending = adding?.kind === "sending";
  const failed = adding?.kind === "failed" ? adding.result : null;
  const gone = failed === "gone";
  return (
    <div className="lb-confirm lb-ask">
      <h2>{STEER.cancelTitle}</h2>
      <p>
        {STEER.cancelOpen}
        <Prose text={queued.title} display="inline" />
        {STEER.cancelClose}
      </p>
      {failed !== null && (
        <div role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {steerFailureText(failed)}
          </StatusMark>
        </div>
      )}
      <div className="lb-confirm-actions">
        <Button
          key={gone ? "gone" : "keep"}
          ref={keepFocus}
          className="lb-outline"
          size="lg"
          label={gone ? UI.close : STEER.cancelKeep}
          isDisabled={sending}
          data-autofocus
          onClick={onClose}
        />
        {!gone && <Button className="lb-danger" size="lg" label={STEER.cancel} isLoading={sending} onClick={onAct} />}
      </div>
    </div>
  );
}

/** 次の周へ回す要求の取り消しの窓。板から消えても開いた時の値で描き、送っている間は閉じない */
export function CancelDialog({
  queued,
  adds,
  onClose,
  onAct,
}: {
  readonly queued: QueuedRequest | null;
  readonly adds: SteeringState["adds"];
  readonly onClose: () => void;
  readonly onAct: (addition: Addition) => void;
}): ReactNode {
  const { STEER } = useCopy();
  const addition: Addition | null = queued && { kind: "cancel", loop: queued.loop, name: queued.name };
  const adding = addition === null ? undefined : adds[additionKey(addition)];
  const sending = adding?.kind === "sending";
  return (
    <BoardDialog
      isOpen={queued !== null}
      onOpenChange={(open) => {
        if (!(open || sending)) {
          onClose();
        }
      }}
      purpose={sending ? "required" : "form"}
      width={440}
      role="alertdialog"
      aria-label={STEER.cancelTitle}
    >
      {queued !== null && addition !== null && (
        <Ask
          queued={queued}
          adding={adding}
          onClose={onClose}
          onAct={() => {
            onAct(addition);
          }}
        />
      )}
    </BoardDialog>
  );
}

import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import type { ReactNode } from "react";
import type { SendStatus } from "@/domain/views/drawer.view";
import { STOP_ICON } from "@/interface/copy/ui-icons";
import { haltRunning, UI } from "@/interface/copy/ui-labels";
import { ConfirmDialog } from "@/interface/parts/ConfirmDialog";
import { SendNote } from "@/interface/parts/SendNote";

/** カンバンの下の「ループを止める」。ランナーは動いている作業を打ち切るので、必ず確認の窓を通す */
export function StopLoop({
  status,
  running,
  confirming,
  onConfirm,
  onStop,
}: {
  readonly status: SendStatus;
  readonly running: number;
  readonly confirming: boolean;
  readonly onConfirm: (open: boolean) => void;
  readonly onStop: () => void;
}): ReactNode {
  const sending = status.busy !== null;
  return (
    <div className="lb-end">
      <Button
        className="lb-outline"
        size="lg"
        label={UI.stop}
        icon={<Icon icon={STOP_ICON} size="sm" />}
        isLoading={sending}
        onClick={() => {
          onConfirm(true);
        }}
      />
      <SendNote sending={sending ? UI.sending : null} failed={status.failed} />
      <ConfirmDialog
        isOpen={confirming}
        onOpenChange={onConfirm}
        title={UI.haltTitle}
        keep={UI.haltKeep}
        act={UI.stop}
        onAct={onStop}
      >
        {running > 0 ? haltRunning(running) : UI.haltIdle}
      </ConfirmDialog>
    </div>
  );
}

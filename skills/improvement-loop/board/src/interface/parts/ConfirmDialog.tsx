import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import { BoardDialog } from "@/interface/parts/BoardDialog";

/** 途中の仕事や記録を捨てる操作の確認の窓。最初の焦点は戻る側 */
export function ConfirmDialog({
  isOpen,
  onOpenChange,
  title,
  keep,
  act,
  onAct,
  children,
}: {
  readonly isOpen: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly title: string;
  readonly keep: string;
  readonly act: string;
  readonly onAct: () => void;
  readonly children: ReactNode;
}): ReactNode {
  return (
    <BoardDialog
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      purpose="form"
      width={440}
      role="alertdialog"
      aria-label={title}
    >
      <div className="lb-confirm">
        <h2>{title}</h2>
        <p>{children}</p>
        <div className="lb-confirm-actions">
          <Button
            className="lb-outline"
            size="lg"
            label={keep}
            data-autofocus
            onClick={() => {
              onOpenChange(false);
            }}
          />
          <Button
            className="lb-danger"
            size="lg"
            label={act}
            onClick={() => {
              onOpenChange(false);
              onAct();
            }}
          />
        </div>
      </div>
    </BoardDialog>
  );
}

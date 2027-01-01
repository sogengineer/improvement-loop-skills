import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import type { MakeNote } from "@/domain/make";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

type Needs = Extract<MakeNote, { kind: "needs" }>;

function Missing({ note }: { readonly note: Needs }): ReactNode {
  const { madeFieldName, needName } = useCopy();
  return (
    <ul className="lb-make-list">
      {note.needs.map((need) => (
        <li key={need.name}>
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {needName(need.name)}
          </StatusMark>
          <p>{need.fix}</p>
        </li>
      ))}
      {note.faults.map((fault) => (
        <li key={fault.field}>
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {madeFieldName(fault.field)}
          </StatusMark>
          <Prose text={fault.message} />
        </li>
      ))}
    </ul>
  );
}

/** 足りない物の窓。何も導入しないので、名と直し方を出して、もう一度確かめられるようにする */
export function MakeNeeds({
  note,
  onRecheck,
  onClose,
}: {
  readonly note: Needs | null;
  readonly onRecheck: () => void;
  readonly onClose: () => void;
}): ReactNode {
  const { MAKE } = useCopy();
  return (
    <BoardDialog
      isOpen={note !== null}
      onOpenChange={(open) => {
        if (!open) {
          onClose();
        }
      }}
      purpose="form"
      width={620}
      role="alertdialog"
      aria-label={MAKE.needsTitle}
    >
      {note !== null && (
        <div className="lb-confirm lb-ask">
          <h2>{MAKE.needsTitle}</h2>
          <Missing note={note} />
          <p>{MAKE.kept}</p>
          <div className="lb-confirm-actions">
            <Button size="lg" variant="primary" label={MAKE.recheck} onClick={onRecheck} />
            <Button size="lg" label={MAKE.close} data-autofocus onClick={onClose} />
          </div>
        </div>
      )}
    </BoardDialog>
  );
}

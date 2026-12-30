import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import { type Changes, MERGE_KEY } from "@/domain/changes";
import type { MergeAskRow } from "@/domain/views/merge.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 新設: 確かめの窓の中身に要る値（流用しない） */
type AskProps = {
  readonly rows: readonly MergeAskRow[];
  readonly changing: Changes[string] | undefined;
  readonly onAsk: DoneMoves["onAsk"];
  readonly onChange: DoneMoves["onChange"];
};

function Ask({ rows, changing, onAsk, onChange }: AskProps): ReactNode {
  const { changeFailureText, mergeAskAct, mergeAskBody, mergeAskNote, mergeAskTitle, UI } = useCopy();
  const sending = changing?.kind === "sending";
  return (
    <div className="lb-confirm lb-ask">
      <h2>{mergeAskTitle(rows)}</h2>
      <p>{mergeAskBody(rows)}</p>
      <ol className="lb-numbered">
        {rows.map((row) => (
          <li key={row.key}>
            <span className="lb-ask-text">
              <span className="lb-done-title">
                <Prose text={row.title} />
              </span>
              <span className="lb-done-note">{mergeAskNote(row)}</span>
            </span>
          </li>
        ))}
      </ol>
      {changing?.kind === "failed" && (
        <div role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {changeFailureText(changing.result)}
          </StatusMark>
        </div>
      )}
      <div className="lb-confirm-actions">
        <Button
          size="lg"
          variant="primary"
          label={mergeAskAct(rows.length)}
          isLoading={sending}
          onClick={() => {
            onChange({ kind: "merge", targets: rows.map((row) => row.target) });
          }}
        />
        <Button
          size="lg"
          label={UI.cancel}
          isDisabled={sending}
          data-autofocus
          onClick={() => {
            onAsk(null);
          }}
        />
      </div>
    </div>
  );
}

/** まとめてマージの確かめの窓。中身は開いた時の行だけで描く。送っている間は、始まったかが分かるまで閉じない */
export function MergeDialog({
  rows,
  changes,
  onAsk,
  onChange,
}: Pick<AskProps, "onAsk" | "onChange"> & {
  readonly rows: AskProps["rows"] | null;
  readonly changes: Changes;
}): ReactNode {
  const { mergeAskTitle } = useCopy();
  const changing = changes[MERGE_KEY];
  const sending = changing?.kind === "sending";
  return (
    <BoardDialog
      isOpen={rows !== null}
      onOpenChange={(open) => {
        if (!(open || sending)) {
          onAsk(null);
        }
      }}
      purpose={sending ? "required" : "form"}
      width={620}
      role="alertdialog"
      aria-label={rows === null ? "" : mergeAskTitle(rows)}
    >
      {rows !== null && <Ask rows={rows} changing={changing} onAsk={onAsk} onChange={onChange} />}
    </BoardDialog>
  );
}

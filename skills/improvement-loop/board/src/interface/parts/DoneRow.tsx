import { CheckboxInput } from "@astryxdesign/core/CheckboxInput";
import { Link } from "@astryxdesign/core/Link";
import { type ReactNode, useId } from "react";
import type { DoneRow as Row } from "@/domain/views/done.view";
import { useCopy } from "@/interface/app/CopyContext";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { Prose } from "@/interface/parts/Prose";
import { PullChip } from "@/interface/parts/StateChip";

/** 名前を隠したチェックは押せる広さが小さいので、44px の範囲を同じ入力の見えない label で覆う */
function Check({ row, onPick }: { readonly row: Row; readonly onPick: DoneMoves["onPick"] }): ReactNode {
  const { pickText } = useCopy();
  const id = useId();
  const name = pickText(row.prs);
  return (
    <span className="lb-done-pick">
      <CheckboxInput
        id={id}
        size="sm"
        label={name}
        aria-label={name}
        isLabelHidden
        value={row.pick === "on"}
        isDisabled={row.pick === "locked"}
        onChange={(on) => {
          onPick([row.key], on);
        }}
      />
      <label className="lb-done-hit" htmlFor={id}>
        <span aria-hidden="true">{name}</span>
      </label>
    </span>
  );
}

/** 完了の一覧の1行。行の全体が1つのリンクなので、中に別のリンクを置かず、チェックは外に置く */
export function DoneRow({ row, onPick }: { readonly row: Row; readonly onPick: DoneMoves["onPick"] }): ReactNode {
  const { doneNoteText } = useCopy();
  const note = doneNoteText(row);
  return (
    <li className={row.pick === null ? undefined : "lb-done-picking"}>
      {row.pick !== null && <Check row={row} onPick={onPick} />}
      <Link
        className="lb-done-row"
        href={row.href}
        type="inherit"
        color="inherit"
        display="block"
        aria-current={row.selected ? "true" : undefined}
      >
        <span className="lb-done-line">
          <span className="lb-done-text">
            <span className="lb-done-title">
              <Prose text={row.title} />
            </span>
            {note !== "" && <span className="lb-done-note">{note}</span>}
          </span>
          <span className="lb-done-state">
            <PullChip state={row.state} />
          </span>
        </span>
      </Link>
    </li>
  );
}

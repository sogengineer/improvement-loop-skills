import { Button } from "@astryxdesign/core/Button";
import { Link } from "@astryxdesign/core/Link";
import { type ReactNode, useRef } from "react";
import type { MergeLeft, MergeNote as Note } from "@/domain/views/merge.view";
import { useCopy } from "@/interface/app/CopyContext";

/** 番号を押すと、その要求の中身を開く。読んでいる中身は勝手に替えない */
function Left({ left }: { readonly left: MergeLeft }): ReactNode {
  const { MERGE_LEFTS, requestName, LIST_JOIN, leftGap } = useCopy();
  return (
    <p>
      {left.items
        .map((item, i) => ({ ...item, join: i === 0 ? "" : LIST_JOIN }))
        .map(({ key, href, prs, join }) => (
          <span key={key}>
            {join}
            <Link href={href} type="inherit" color="inherit" hasUnderline>
              {requestName(prs)}
            </Link>
          </span>
        ))}
      {leftGap(left.items.at(-1)?.prs.length !== 0)}
      {MERGE_LEFTS[left.result]}
    </p>
  );
}

/** 一覧の上の、進み具合と結果。読み上げるために入れ物は残し、閉じた後と窓の後の焦点もここで受ける */
export function MergeNote({
  note,
  onClose,
}: {
  readonly note: Note | null;
  readonly onClose: (id: number) => void;
}): ReactNode {
  const { mergeNoteText, UI } = useCopy();
  const box = useRef<HTMLDivElement>(null);
  return (
    <div className="lb-merge-note" ref={box} role="status" tabIndex={-1}>
      {note !== null && (
        <div className="lb-merge-note-box">
          <div className="lb-merge-note-text">
            <p>{mergeNoteText(note)}</p>
            {note.kind === "done" && note.left.map((left) => <Left key={left.result} left={left} />)}
          </div>
          {(note.kind === "done" || note.kind === "canceled") && (
            <Button
              className="lb-outline"
              size="lg"
              label={UI.close}
              onClick={() => {
                box.current?.focus();
                onClose(note.id);
              }}
            />
          )}
        </div>
      )}
    </div>
  );
}

import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode } from "react";
import type { FreeText } from "@/contract/free-text";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

const SHOWN = 5;
const CUT_LINES = 3;

/** 新設: 箇条の1行。自由文は比べられないので、並びの番号から作った id を key にする（流用しない） */
type Row = { readonly id: string; readonly text: FreeText };

const rowsOf = (items: readonly FreeText[]): readonly Row[] =>
  items.map((text, i) => ({ id: `row-${String(i)}`, text }));

function Rows({
  rows,
  lines,
  more = 0,
}: {
  readonly rows: readonly Row[];
  readonly lines: number;
  readonly more?: number;
}): ReactNode {
  const { moreLines } = useCopy();
  return (
    <ul className="lb-list">
      {rows.map(({ id, text }) => (
        <li key={id}>
          <Prose text={text} maxLines={lines} />
        </li>
      ))}
      {more > 0 && <li>{moreLines(more)}</li>}
    </ul>
  );
}

/** 自由文の箇条。6件目からは畳み、whole でなければ1つを3行で切る。more は配る側が切った行の数で、開いても出せない */
export function TextList({
  items,
  more = 0,
  whole = false,
}: {
  readonly items: readonly FreeText[];
  readonly more?: number;
  readonly whole?: boolean;
}): ReactNode {
  const { unfoldText } = useCopy();
  const rows = rowsOf(items);
  const lines = whole ? 0 : CUT_LINES;
  const rest = rows.slice(SHOWN);
  if (rest.length === 0) {
    return <Rows rows={rows} lines={lines} more={more} />;
  }
  return (
    <div className="lb-list-long">
      <Rows rows={rows.slice(0, SHOWN)} lines={lines} />
      <Collapsible defaultIsOpen={false} trigger={<span className="lb-list-rest">{unfoldText(rest.length)}</span>}>
        <Rows rows={rest} lines={lines} />
      </Collapsible>
      {more > 0 && <Rows rows={[]} lines={lines} more={more} />}
    </div>
  );
}

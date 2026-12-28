import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode } from "react";

/** 畳んだ一覧の開閉。見出しと件数の下に中身を置く */
export function FoldList({
  title,
  count,
  open = false,
  listClass,
  children,
}: {
  readonly title: string;
  readonly count?: number;
  readonly open?: boolean;
  readonly listClass?: string;
  readonly children: ReactNode;
}): ReactNode {
  return (
    <div className="lb-fold">
      <Collapsible
        defaultIsOpen={open}
        trigger={
          <span className="lb-fold-head">
            {title}
            {count !== undefined && <span className="lb-fold-count">{count}</span>}
          </span>
        }
      >
        <ul className={listClass === undefined ? "lb-fold-body" : `lb-fold-body ${listClass}`}>{children}</ul>
      </Collapsible>
    </div>
  );
}

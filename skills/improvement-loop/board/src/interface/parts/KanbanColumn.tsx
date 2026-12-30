import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import type { ReactNode } from "react";
import type { ColumnId, ColumnView } from "@/domain/views/kanban.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FOLDED_ICON } from "@/interface/copy/ui-icons";
import { type OnCancel, ThemeCard } from "@/interface/parts/ThemeCard";

/** 列1つ。マージできる数の行は、数が無い間も高さを保ち、届いたときにカードを動かさない */
export function KanbanColumn({
  column,
  onUnfold,
  onCancel,
}: {
  readonly column: ColumnView;
  readonly onUnfold: (column: ColumnId) => void;
  readonly onCancel: OnCancel;
}): ReactNode {
  const { COLUMN_NAMES, moreText, readyText, UI } = useCopy();
  const { id, count, cards, hidden, ready } = column;
  return (
    <section className="lb-col" data-empty={cards.length === 0}>
      <header className="lb-col-head">
        <h2>{COLUMN_NAMES[id]}</h2>
        <span className="lb-col-count">{count}</span>
      </header>
      {id === "merge" && cards.length > 0 && (
        <p className="lb-col-ready" data-some={ready !== null && ready > 0}>
          {ready !== null && readyText(ready)}
        </p>
      )}
      {cards.length === 0 ? (
        <p className="lb-col-none">{UI.emptyColumn}</p>
      ) : (
        <ul className="lb-cards">
          {cards.map((card) => (
            <ThemeCard key={card.key} card={card} onCancel={onCancel} />
          ))}
        </ul>
      )}
      {hidden > 0 && (
        <div className="lb-more">
          <Button
            variant="ghost"
            size="lg"
            width="100%"
            label={moreText(hidden)}
            endContent={<Icon icon={FOLDED_ICON} size="sm" />}
            onClick={() => {
              onUnfold(id);
            }}
          />
        </div>
      )}
    </section>
  );
}

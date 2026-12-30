import type { ReactNode } from "react";
import type { ColumnId, ColumnView } from "@/domain/views/kanban.view";
import { useCopy } from "@/interface/app/CopyContext";
import { KanbanColumn } from "@/interface/parts/KanbanColumn";
import type { OnCancel } from "@/interface/parts/ThemeCard";

/** 5列をいつも出す。幅の狭い所では CSS が同じ並びを縦にする */
export function Kanban({
  columns,
  onUnfold,
  onCancel,
}: {
  readonly columns: readonly ColumnView[];
  readonly onUnfold: (column: ColumnId) => void;
  readonly onCancel: OnCancel;
}): ReactNode {
  const { UI } = useCopy();
  return (
    <section className="lb-kanban" aria-label={UI.kanban}>
      {columns.map((column) => (
        <KanbanColumn key={column.id} column={column} onUnfold={onUnfold} onCancel={onCancel} />
      ))}
    </section>
  );
}

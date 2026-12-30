import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode } from "react";
import type { foldsView } from "@/domain/views/kanban.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FoldList } from "@/interface/parts/FoldList";
import { Prose } from "@/interface/parts/Prose";

type FoldsView = ReturnType<typeof foldsView>;

/** FoldList を入れ子にしない: 題が自由文（字にできるのは Prose だけ）で、件数も下の一覧も持たない */
function Deferred({ items }: { readonly items: FoldsView["deferred"] }): ReactNode {
  const { UI } = useCopy();
  return items.map((item) => (
    <li key={item.key}>
      <Collapsible
        defaultIsOpen={false}
        trigger={
          <span className="lb-deferred-title">
            <Prose text={item.title} />
          </span>
        }
      >
        <p className="lb-sup">
          {UI.reconsider}
          <Prose text={item.reconsider} display="inline" />
        </p>
      </Collapsible>
    </li>
  ));
}

/** 見送った要求の、畳んだ一覧。打ち切りとマージ済みは完了の一覧に出る */
export function Folds({ deferred, ended }: FoldsView & { readonly ended: boolean }): ReactNode {
  const { UI } = useCopy();
  return deferred.length === 0 ? null : (
    <div className="lb-folds">
      <FoldList title={UI.deferredFold} count={deferred.length} open={ended} listClass="lb-deferred">
        <Deferred items={deferred} />
      </FoldList>
    </div>
  );
}

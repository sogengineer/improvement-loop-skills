import type { ReactNode } from "react";
import type { FreeText } from "@/contract/free-text";
import { UI } from "@/interface/copy/ui-labels";
import { TextList } from "@/interface/parts/TextList";

/** 受け入れの条件。null はまだ決まっていないことで、決まった上での0件とは分ける */
export function Criteria({ criteria }: { readonly criteria: readonly FreeText[] | null }): ReactNode {
  return criteria?.length === 0 ? null : (
    <div className="lb-sec">
      <h3>{UI.criteria}</h3>
      {criteria === null ? <p>{UI.criteriaLater}</p> : <TextList items={criteria} whole />}
    </div>
  );
}

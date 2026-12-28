import type { ReactNode } from "react";
import { OFFLINE_ICON } from "@/interface/copy/ui-icons";
import { staleLabel } from "@/interface/copy/ui-labels";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 更新が止まった知らせ。引き出しは頭の行を覆うので、両方に同じ物を出す */
export function StaleNote({ clock }: { readonly clock: string }): ReactNode {
  return (
    <span className="lb-runner">
      <StatusMark tone="stopped" icon={OFFLINE_ICON}>
        {staleLabel(clock)}
      </StatusMark>
    </span>
  );
}

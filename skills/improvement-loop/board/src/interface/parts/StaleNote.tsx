import type { ReactNode } from "react";
import { useCopy } from "@/interface/app/CopyContext";
import { OFFLINE_ICON } from "@/interface/copy/ui-icons";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 更新が止まった知らせ。引き出しは頭の行を覆うので、両方に同じ物を出す */
export function StaleNote({ clock }: { readonly clock: string }): ReactNode {
  const { staleLabel } = useCopy();
  return (
    <span className="lb-runner">
      <StatusMark tone="stopped" icon={OFFLINE_ICON}>
        {staleLabel(clock)}
      </StatusMark>
    </span>
  );
}

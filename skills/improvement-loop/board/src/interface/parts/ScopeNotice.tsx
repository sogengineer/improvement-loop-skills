import type { ReactNode } from "react";
import type { ScopeState } from "@/domain/scope";
import { SCOPE_ICONS } from "@/interface/copy/ui-icons";
import { SCOPE_NOTES } from "@/interface/copy/ui-labels";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 範囲に出せるループが無いときの知らせ。左の一覧から選び直せるので、ボタンは持たない */
export function ScopeNotice({ kind }: { readonly kind: Exclude<ScopeState, "ok"> }): ReactNode {
  return (
    <div className="lb-scope-notice" role="status">
      <StatusMark tone={kind === "unreadable" ? "stopped" : "mute"} icon={SCOPE_ICONS[kind]}>
        {SCOPE_NOTES[kind]}
      </StatusMark>
    </div>
  );
}

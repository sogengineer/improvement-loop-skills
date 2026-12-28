import type { ReactNode } from "react";
import type { FailedResult } from "@/domain/views/drawer.view";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { sendFailure } from "@/interface/copy/ui-labels";
import { StatusMark } from "@/interface/parts/StatusMark";

/** ボタンの横の、送っている様子と送れなかった理由 */
export function SendNote({
  sending,
  failed,
}: {
  readonly sending: string | null;
  readonly failed: FailedResult | null;
}): ReactNode {
  if (sending !== null) {
    return <span className="lb-sup">{sending}</span>;
  }
  return failed === null ? null : (
    <span role="alert">
      <StatusMark tone="stopped" icon={FAILED_ICON}>
        {sendFailure(failed)}
      </StatusMark>
    </span>
  );
}

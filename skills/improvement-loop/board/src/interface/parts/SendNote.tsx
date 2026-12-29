import type { ReactNode } from "react";
import type { FailedResult } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { StatusMark } from "@/interface/parts/StatusMark";

/** ボタンの横の、送っている様子と送れなかった理由 */
export function SendNote({
  sending,
  failed,
}: {
  readonly sending: string | null;
  readonly failed: FailedResult | null;
}): ReactNode {
  const { sendFailure } = useCopy();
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

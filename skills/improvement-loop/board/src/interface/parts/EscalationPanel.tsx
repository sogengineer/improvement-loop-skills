import type { ReactNode, Ref } from "react";
import type { EscalationAsk } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { PrLink } from "@/interface/parts/PrLink";

/** エスカレーションの中身。何が起きたかと、もう一度試すときの注意 */
export function EscalationPanel({
  ask,
  headRef,
}: {
  readonly ask: EscalationAsk;
  readonly headRef: Ref<HTMLHeadingElement>;
}): ReactNode {
  const { UI } = useCopy();
  const { escalation, url, number } = ask;
  return (
    <>
      <h2 ref={headRef} tabIndex={-1}>
        {escalation.title}
      </h2>
      <div className="lb-sec">
        <h3>{UI.whatHappened}</h3>
        <p>{escalation.what}</p>
        {url !== null && (
          <span className="lb-pr-start">
            <PrLink number={number} url={url} full />
          </span>
        )}
      </div>
      <div className="lb-sec">
        <h3>{UI.retryHead}</h3>
        <p>{escalation.retry}</p>
      </div>
    </>
  );
}

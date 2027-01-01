import { Button } from "@astryxdesign/core/Button";
import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode } from "react";
import type { OrderFault, Origin } from "@/domain/make-order";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

export function FaultText({ fault }: { readonly fault: OrderFault }): ReactNode {
  const { makeFaultText } = useCopy();
  return fault.kind === "refused" ? <Prose text={fault.message} display="inline" /> : makeFaultText(fault);
}

/** 注文の欄1つ。閉じたままでも、値・出どころ・直せない理由が読める */
export function MakeField({
  name,
  value,
  origin,
  faults,
  onReset,
  children,
}: {
  readonly name: string;
  readonly value: string;
  readonly origin: Origin;
  readonly faults: readonly OrderFault[];
  readonly onReset: () => void;
  readonly children: ReactNode;
}): ReactNode {
  const { MAKE, MAKE_ORIGINS } = useCopy();
  return (
    <li className="lb-make-field">
      <Collapsible
        defaultIsOpen={false}
        trigger={
          <span className="lb-make-trigger">
            <span className="lb-make-name">
              {name}
              <span className="lb-make-tag">{MAKE_ORIGINS[origin]}</span>
            </span>
            <span className="lb-make-value">{value}</span>
          </span>
        }
      >
        <div className="lb-make-edit">
          {children}
          <Button className="lb-outline" size="lg" label={MAKE.reset} onClick={onReset} />
        </div>
      </Collapsible>
      {faults.map((fault) => (
        <div key={`${fault.kind}${"word" in fault ? fault.word : ""}`} role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            <FaultText fault={fault} />
          </StatusMark>
        </div>
      ))}
    </li>
  );
}

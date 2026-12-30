import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import { useCopy } from "@/interface/app/CopyContext";

/** 選んだ要求があるときに、一覧の下に出す欄 */
export function PickBar({
  count,
  onUnpick,
  onMerge,
}: {
  readonly count: number;
  readonly onUnpick: () => void;
  readonly onMerge: () => void;
}): ReactNode {
  const { mergePickedText, pickedText, UI } = useCopy();
  return (
    <div className="lb-pick-bar">
      <span className="lb-pick-count">{pickedText(count)}</span>
      <div className="lb-pick-actions">
        <Button size="lg" label={UI.unpick} onClick={onUnpick} />
        <Button size="lg" variant="primary" label={mergePickedText(count)} onClick={onMerge} />
      </div>
    </div>
  );
}

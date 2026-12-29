import type { ReactNode } from "react";
import type { PillView } from "@/domain/views/head.view";
import { useCopy } from "@/interface/app/CopyContext";
import { PILL_ICONS } from "@/interface/copy/ui-icons";
import { SpinLight } from "@/interface/parts/SpinLight";
import { StatusMark } from "@/interface/parts/StatusMark";

const TONES = {
  stopping: "mute",
  down: "stopped",
  limited: "mute",
  halted: "mute",
  stalled: "stopped",
  quiet: "mute",
  running: "now",
  intake: "now",
} as const;

/** ランナーの合図。画面で回る光を出すのはここの1つだけ */
export function RunnerPill({ view }: { readonly view: PillView }): ReactNode {
  const { pillText } = useCopy();
  return (
    <SpinLight lit={view.lit}>
      <span className="lb-runner">
        <StatusMark tone={TONES[view.kind]} icon={PILL_ICONS[view.kind]}>
          {pillText(view)}
        </StatusMark>
      </span>
    </SpinLight>
  );
}

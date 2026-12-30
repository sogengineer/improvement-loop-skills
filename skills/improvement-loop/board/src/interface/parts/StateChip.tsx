import { Badge } from "@astryxdesign/core/Badge";
import type { ReactNode } from "react";
import type { Tone } from "@/domain/marks";
import type { PullView } from "@/domain/views/pull.view";
import { useCopy } from "@/interface/app/CopyContext";

const PULL_TONES: Readonly<Record<PullView["state"], Tone>> = {
  conflict: "stopped",
  failed: "stopped",
  merging: "now",
  checking: "now",
  draft: "mute",
  unheard: "mute",
  asking: "mute",
  waiting: "mute",
  unapproved: "ask",
  ready: "done",
  merged: "mute",
  abandoned: "mute",
  going: "now",
};

const CHIPS = { done: "green", now: "blue", ask: "yellow", stopped: "red", mute: "neutral" } as const;

/** 状態の字と色の組。色だけに頼らないよう、字を必ず受ける */
export function StateChip({ tone, children }: { readonly tone: Tone; readonly children: string }): ReactNode {
  return <Badge className="lb-chip" variant={CHIPS[tone]} label={children} />;
}

/** PR の今の様子。カンバンと完了の一覧と中身で、同じ字と色にそろえる */
export function PullChip({ state }: { readonly state: PullView["state"] }): ReactNode {
  const { PULL_STATES } = useCopy();
  return <StateChip tone={PULL_TONES[state]}>{PULL_STATES[state]}</StateChip>;
}

import type { StepId, ThemeState } from "@/contract/loop-board.types";

/** 新設: 状態の印の色の組。done は済み（緑）、now は実行中、ask はあなたの対応待ち、stopped は止まった、mute はほか（流用しない） */
export type Tone = "done" | "now" | "ask" | "stopped" | "mute";

/** 新設: 状態の印の形。アイコンは interface/copy の表がこの種類から引く（流用しない） */
export type MarkKind =
  | "asking"
  | "escalated"
  | "received"
  | "ready"
  | "draft"
  | "merged"
  | "abandoned"
  | "rescheduled"
  | "paused"
  | "waiting"
  | "running"
  | "redoing"
  | "notStarted"
  | "checking"
  | "reviewing"
  | "accepting"
  | "publishing";

/** 新設: 状態の印1つ（流用しない） */
export type Mark = { readonly kind: MarkKind; readonly tone: Tone };

/** 新設: 印を決めるのに要るテーマの値だけ（流用しない） */
export type Marked = { readonly state: ThemeState; readonly lap: number; readonly draft: boolean };

function runningMark(lap: number): Mark {
  return { kind: lap > 1 ? "redoing" : "running", tone: "now" };
}

/** テーマの状態から印を決める。言葉では決めない */
export function stateMark({ state, lap, draft }: Marked): Mark {
  switch (state) {
    case "asking":
      return { kind: "asking", tone: "ask" };
    case "escalated":
      return { kind: "escalated", tone: "stopped" };
    case "awaiting_merge":
      return { kind: draft ? "draft" : "ready", tone: "mute" };
    case "merged":
      return { kind: "merged", tone: "done" };
    case "running":
      return runningMark(lap);
    case "received":
    case "abandoned":
    case "rescheduled":
    case "paused":
    case "waiting":
      return { kind: state, tone: "mute" };
  }
}

/** 新設: カードの状態の字を決めるのに要る値。ステップと始めたかまで見る（流用しない: 道の図は Marked） */
export type CardMarked = Marked & { readonly step: StepId; readonly started: boolean };

const RUNNING_KINDS: Partial<Record<StepId, MarkKind>> = {
  check: "checking",
  review: "reviewing",
  accept: "accepting",
  publish: "publishing",
};

/** 1つの列にまとめたステップは、状態の字で見分ける */
export function cardMark(theme: CardMarked): Mark {
  if (theme.state === "waiting" && !theme.started) {
    return { kind: "notStarted", tone: "mute" };
  }
  const kind = theme.state === "running" ? RUNNING_KINDS[theme.step] : undefined;
  return kind === undefined ? stateMark(theme) : { kind, tone: "now" };
}

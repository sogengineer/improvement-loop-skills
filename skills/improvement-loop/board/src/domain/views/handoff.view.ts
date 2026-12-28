import type { FreeText, Handoff, HandoffGroup, StepId, ThemeDetail, Visit } from "@/contract/loop-board.types";

/** 新設: 駅の下の時間の言葉になる値。日本語は ui-labels が持つ（流用しない） */
export type StationNote =
  | { readonly kind: "took" | "about"; readonly minutes: number }
  | { readonly kind: "since" | "from"; readonly clock: string }
  | { readonly kind: "tries"; readonly count: number }
  | { readonly kind: "abandoned" | "now" | "none" };

/** 新設: 駅の呼び方。その道で1回しか通らないステップは lap が null（流用しない） */
export type StopName = { readonly name: string; readonly lap: number | null };
/** 新設: 押して移れる駅。これから通る駅は href が null（流用しない） */
export type StopLink = StopName & { readonly href: string | null };
/** 新設: 受け渡しの相手。駅か、受け付けか、利用者（流用しない） */
export type Source = { readonly kind: "step"; readonly stop: StopLink } | { readonly kind: "intake" | "you" };
/** 新設: 受け渡しの1組。from の番号は駅の呼び方と href に直してある（流用しない: 契約の HandoffGroup） */
export type GroupView = Omit<HandoffGroup, "from"> & { readonly from: Source | null };

/** 新設: したことの文を作る元の値（流用しない） */
export type DidView = {
  readonly step: StepId;
  readonly phase: "idle" | "running" | "stopped" | "done";
  readonly end: Handoff["end"];
  readonly count: number | null;
  readonly commits: readonly FreeText[];
  readonly again: Handoff["did"]["again"];
};

/** 新設: 選んだ駅の受け渡し1つの見せる形（流用しない） */
export type HandoffView = {
  readonly at: number;
  readonly stop: StopName;
  readonly who: Handoff["who"];
  readonly note: StationNote;
  readonly prev: string | null;
  readonly next: string | null;
  readonly received: readonly GroupView[];
  readonly did: DidView;
  readonly sent: readonly GroupView[];
  readonly to: Source | null;
  readonly end: Handoff["end"];
};

/** 新設: 受け渡しを組み立てる側が持つ値。名前の表・時刻の字・URL は呼び出し側が決める（流用しない） */
export type HandoffContext = {
  readonly names: ReadonlyMap<StepId, string>;
  readonly note: StationNote;
  readonly started: boolean;
  readonly href: (at: number) => string;
};

function stopName(path: readonly Visit[], visit: Visit, names: HandoffContext["names"]): StopName {
  const passes = path.filter((v) => v.step === visit.step).length;
  return { name: String(names.get(visit.step)), lap: passes > 1 ? visit.lap : null };
}

function sourceOf(from: HandoffGroup["from"], links: readonly StopLink[]): Source | null {
  if (from === null) {
    return null;
  }
  if (from.kind !== "step") {
    return { kind: from.kind };
  }
  const stop = from.at === null ? undefined : links[from.at];
  return stop === undefined ? null : { kind: "step", stop };
}

/** 渡した先。問いは利用者へ、打ち切り・終わっていない駅・最後の駅には先が無い */
function receiver(end: Handoff["end"], next: StopLink | undefined): Source | null {
  if (end === "ask") {
    return { kind: "you" };
  }
  return end === null || end === "abandon" || next === undefined ? null : { kind: "step", stop: next };
}

/** 受け取った物があれば1度は起こした駅。使用量の上限などで止まっている間も「まだ」とは言わない */
function phaseOf(visit: Visit, { end, received }: Handoff, started: boolean): DidView["phase"] {
  if (visit.state === "done" || end !== null) {
    return "done";
  }
  if (started) {
    return "running";
  }
  return received.length > 0 ? "stopped" : "idle";
}

/** at の駅の受け渡し。受け渡しの無い番号（済みも今も無い道を含む）は null */
export function handoffView(detail: ThemeDetail, at: number, ctx: HandoffContext): HandoffView | null {
  const visit = detail.path[at];
  const handoff = detail.handoffs[at];
  if (visit === undefined || handoff === undefined) {
    return null;
  }
  const links = detail.path.map(
    (v, i): StopLink => ({
      ...stopName(detail.path, v, ctx.names),
      href: v.state === "ahead" ? null : ctx.href(i),
    }),
  );
  const view = (group: HandoffGroup): GroupView => ({ ...group, from: sourceOf(group.from, links) });
  const { end, who, did } = handoff;
  return {
    at,
    stop: stopName(detail.path, visit, ctx.names),
    who,
    note: ctx.note,
    prev: at > 0 ? ctx.href(at - 1) : null,
    next: links[at + 1]?.href ?? null,
    received: handoff.received.map(view),
    did: { step: visit.step, phase: phaseOf(visit, handoff, ctx.started), end, ...did },
    sent: handoff.sent.map(view),
    to: receiver(end, links[at + 1]),
    end,
  };
}

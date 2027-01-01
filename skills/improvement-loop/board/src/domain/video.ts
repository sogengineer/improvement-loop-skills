import type { VideoJob, VideoRefusal, VideoReply } from "@/contract/loop-board.types";
import type { VideoFetch } from "@/domain/poll-plan";
import type { Item } from "@/domain/route";
import { itemKey } from "@/domain/sending";

/** 新設: 解説動画の送る口へ出す操作。repo と replacing は画面の字にだけ使い、送らない（流用しない: Change は見た PR を持つ） */
export type VideoAsk = { readonly item: Item; readonly number: number } & (
  | { readonly act: "choose"; readonly repo: string; readonly replacing: boolean }
  | { readonly act: "chooseMade"; readonly repo: string; readonly replacing: boolean; readonly id: string }
  | { readonly act: "attach"; readonly pick: string }
  | { readonly act: "remove"; readonly seen: string }
  | { readonly act: "cancel"; readonly pick: string }
);

type Review = Extract<VideoReply, { kind: "review" }>["review"];
export type LostResult = Extract<VideoReply, { kind: "lost" }>["result"];

/** 新設: 利用者が押してから、様子が届くまでの覚え（流用しない: 配る側の様子は押した直後を持たない） */
export type VideoNote =
  | { readonly kind: "choosing" }
  | { readonly kind: "sending"; readonly act: "attach" | "remove" }
  | { readonly kind: "refused"; readonly why: VideoRefusal }
  | { readonly kind: "lost"; readonly result: LostResult };

/** 新設: 確かめの窓。見直しは選んだ写し1つにつき1つ（流用しない） */
export type VideoDialogState =
  | {
      readonly kind: "review";
      readonly item: Item;
      readonly number: number;
      readonly repo: string;
      readonly replacing: boolean;
      readonly review: Review;
      readonly watched: boolean;
      readonly unplayable: boolean;
      readonly note: VideoNote | null;
      readonly made?: string;
    }
  | { readonly kind: "remove"; readonly item: Item; readonly number: number; readonly seen: string };

/** 新設: 解説動画の画面の状態。鍵は要求と PR の番号（流用しない） */
export type VideoBoard = {
  readonly dialog: VideoDialogState | null;
  readonly notes: Readonly<Record<string, VideoNote>>;
  readonly jobs: Readonly<Record<string, VideoJob>>;
  readonly picks: Readonly<Record<string, string>>;
  readonly marks: Readonly<Record<string, string>>;
  readonly seen: Readonly<Record<string, number>>;
  readonly selected: Readonly<Record<string, number>>;
  readonly watchedMade?: string;
};

export const NO_VIDEO: VideoBoard = { dialog: null, notes: {}, jobs: {}, picks: {}, marks: {}, seen: {}, selected: {} };

export type VideoAction =
  | { readonly type: "videoSelected"; readonly item: Item; readonly number: number }
  | { readonly type: "videoAsked"; readonly ask: VideoAsk }
  | { readonly type: "videoReplied"; readonly ask: VideoAsk; readonly reply: VideoReply }
  | { readonly type: "videoHeard"; readonly item: Item; readonly fetched: VideoFetch }
  | { readonly type: "videoPlayed"; readonly ranges: readonly PlayedRange[]; readonly duration: number }
  | { readonly type: "videoUnplayable" }
  | { readonly type: "videoRemoveAsked"; readonly item: Item; readonly number: number; readonly seen: string }
  | { readonly type: "videoClosed" };

export type PlayedRange = readonly [number, number];

export const videoKey = (item: Item, number: number): string => JSON.stringify([itemKey(item), number]);

const EDGE = 0.25;
const EDGE_SHARE = 0.05;
const SEAM = 0.001;

const LOST_LIMIT = 10;

/** ended は飛ばしても来る。端の丸め（短い動画は割合）を途中の切れ目に使うと、飛ばした時間も通る */
export function watchedAll(ranges: readonly PlayedRange[], duration: number): boolean {
  if (!(Number.isFinite(duration) && duration > 0)) {
    return false;
  }
  const edge = Math.min(EDGE, duration * EDGE_SHARE);
  let reached = 0;
  for (const [index, [start, end]] of ranges.toSorted(([a], [b]) => a - b).entries()) {
    if (start > reached + (index === 0 ? edge : SEAM)) {
      return false;
    }
    reached = Math.max(reached, end);
  }
  return reached >= duration - edge;
}

/** だれでも見られる動画は、最後まで見てから付ける */
export const canAttach = ({ review, watched }: Extract<VideoDialogState, { kind: "review" }>): boolean =>
  !review.public || watched;

/** 選んだ番号が PR の中に無ければ、1つ目にする */
export function selectedPull(video: VideoBoard, item: Item, numbers: readonly number[]): number | null {
  const chosen = video.selected[itemKey(item)];
  return (chosen !== undefined && numbers.includes(chosen) ? chosen : numbers[0]) ?? null;
}

const without = <T>(record: Readonly<Record<string, T>>, key: string): Readonly<Record<string, T>> =>
  Object.fromEntries(Object.entries(record).filter(([name]) => name !== key));

const noted = (video: VideoBoard, key: string, note: VideoNote | null): VideoBoard => ({
  ...video,
  notes: note === null ? without(video.notes, key) : { ...video.notes, [key]: note },
});

/** 確かめの窓が同じ PR の物なら、その覚えも替える */
function onDialog(video: VideoBoard, key: string, note: VideoNote | null): VideoBoard {
  const { dialog } = video;
  return dialog?.kind === "review" && videoKey(dialog.item, dialog.number) === key
    ? { ...video, dialog: { ...dialog, note } }
    : video;
}

const both = (video: VideoBoard, key: string, note: VideoNote | null): VideoBoard =>
  onDialog(noted(video, key, note), key, note);

function asked(video: VideoBoard, ask: VideoAsk): VideoBoard {
  const key = videoKey(ask.item, ask.number);
  switch (ask.act) {
    case "choose":
    case "chooseMade":
      return both(video, key, { kind: "choosing" });
    case "cancel":
      return video;
    case "attach":
    case "remove": {
      const sent = noted(video, key, { kind: "sending", act: ask.act });
      const picks = ask.act === "attach" ? { ...sent.picks, [key]: ask.pick } : sent.picks;
      const marks = ask.act === "remove" ? { ...sent.marks, [key]: ask.seen } : sent.marks;
      const seen = { ...sent.seen, [key]: video.jobs[key]?.turn ?? video.seen[key] ?? 0 };
      return { ...sent, dialog: null, picks, marks, seen, jobs: without(sent.jobs, key) };
    }
  }
}

function reviewed(video: VideoBoard, ask: VideoAsk, review: Review): VideoBoard {
  if (ask.act !== "choose" && ask.act !== "chooseMade") {
    return video;
  }
  const { item, number, repo, replacing } = ask;
  const made = ask.act === "chooseMade" ? { made: ask.id } : {};
  const dialog = { kind: "review", item, number, repo, replacing, review, ...made } as const;
  const watched = ask.act === "chooseMade" && video.watchedMade === ask.id;
  return {
    ...noted(video, videoKey(item, number), null),
    dialog: { ...dialog, watched, unplayable: false, note: null },
  };
}

function replied(video: VideoBoard, ask: VideoAsk, reply: VideoReply): VideoBoard {
  if (ask.act === "cancel") {
    return video;
  }
  const key = videoKey(ask.item, ask.number);
  switch (reply.kind) {
    case "review":
      return reviewed(video, ask, reply.review);
    case "canceled":
      return both(video, key, null);
    case "started":
    case "recorded":
      return video;
    case "refused":
      return both(video, key, { kind: "refused", why: reply.why });
    case "lost":
      return both(video, key, { kind: "lost", result: reply.result });
  }
}

/** 返りを失った後は、送る前に見た仕事より新しい物だけを今回の物とする。古い物で消すと前の結果が出る */
const answered = (note: VideoNote | undefined, job: VideoJob, seen: number): boolean =>
  note?.kind === "sending" || (note?.kind === "lost" && (job.working || job.turn > seen));

function heard(video: VideoBoard, item: Item, fetched: VideoFetch): VideoBoard {
  if (fetched.kind !== "ok") {
    return video;
  }
  const found = fetched.jobs.map((job) => [videoKey(item, job.number), job] as const);
  const notes = found.reduce(
    (left, [key, job]) => (answered(left[key], job, video.seen[key] ?? 0) ? without(left, key) : left),
    video.notes,
  );
  return { ...video, notes, jobs: { ...video.jobs, ...Object.fromEntries(found) } };
}

function played(video: VideoBoard, ranges: readonly PlayedRange[], duration: number): VideoBoard {
  const { dialog } = video;
  if (dialog?.kind !== "review" || dialog.watched || !watchedAll(ranges, duration)) {
    return video;
  }
  const seen = dialog.made === undefined ? {} : { watchedMade: dialog.made };
  return { ...video, ...seen, dialog: { ...dialog, watched: true } };
}

/** 新設: 様子読みの途中の覚え。worked は本文を読み直すか（流用しない） */
export type Watched = { readonly worked: boolean; readonly lost: number; readonly done: boolean };

/** 作業が無いと分かったか、続けて読めなければ終える。開き直すとまた読む */
export function watched({ worked, lost }: Watched, result: VideoFetch): Watched {
  const working = result.kind === "ok" && result.jobs.some((job) => job.working);
  const missed = result.kind === "ok" ? 0 : lost + 1;
  const idle = result.kind === "ok" && !working;
  return { worked: worked || working, lost: missed, done: idle || missed >= LOST_LIMIT };
}

export function videoReduced(video: VideoBoard, action: VideoAction): VideoBoard {
  switch (action.type) {
    case "videoSelected":
      return { ...video, selected: { ...video.selected, [itemKey(action.item)]: action.number } };
    case "videoAsked":
      return asked(video, action.ask);
    case "videoReplied":
      return replied(video, action.ask, action.reply);
    case "videoHeard":
      return heard(video, action.item, action.fetched);
    case "videoPlayed":
      return played(video, action.ranges, action.duration);
    case "videoUnplayable":
      return video.dialog?.kind === "review" ? { ...video, dialog: { ...video.dialog, unplayable: true } } : video;
    case "videoRemoveAsked":
      return { ...video, dialog: { kind: "remove", item: action.item, number: action.number, seen: action.seen } };
    case "videoClosed":
      return { ...video, dialog: null };
  }
}

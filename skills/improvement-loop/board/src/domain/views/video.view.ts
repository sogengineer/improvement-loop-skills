import type { FreeText, PullDetail, Theme, VideoJob, VideoRefusal, VideoState } from "@/contract/loop-board.types";
import { numberedCount } from "@/domain/pulls";
import type { Item } from "@/domain/route";
import { type LostResult, selectedPull, type VideoAsk, type VideoBoard, videoKey } from "@/domain/video";

/** 新設: ボタンの横に出す、今の様子1つ（流用しない: Changing は PR への操作の語） */
export type VideoStatus =
  | { readonly kind: "choosing" }
  | { readonly kind: "working"; readonly act: "attach" | "remove" }
  | { readonly kind: "refused"; readonly why: VideoRefusal }
  | { readonly kind: "lost"; readonly result: LostResult }
  | {
      readonly kind: "result";
      readonly act: "attach" | "remove";
      readonly result: "done" | "partial" | "unchanged" | "unknown";
      readonly others: "" | "edited" | "unchecked";
      readonly why: VideoRefusal | null;
      readonly said: FreeText;
    };

/** 新設: 中身の解説動画の欄。アプリのほかでは、できる所を1文で知らせる（流用しない） */
export type VideoView =
  | { readonly kind: "appOnly" }
  | {
      readonly kind: "panel";
      readonly item: Item;
      readonly choices: readonly number[];
      readonly number: number;
      readonly repo: string;
      readonly url: string | null;
      readonly body: VideoState;
      readonly attach: "attach" | "replace" | null;
      readonly remove: boolean;
      readonly mark: string;
      readonly busy: boolean;
      readonly status: VideoStatus | null;
      readonly openPull: boolean;
      readonly retry: VideoAsk | null;
    };

/** 新設: 欄を決めるのに要る値（流用しない） */
export type VideoLook = {
  readonly item: Item;
  readonly theme: Theme;
  readonly app: boolean | null;
  readonly pulls: readonly PullDetail[];
  readonly video: VideoBoard;
};

type Result = Extract<VideoStatus, { kind: "result" }>;

const resultOf = ({ act, result, others, refused, said }: VideoJob): Result | null =>
  result === "" ? null : { kind: "result", act, result, others, why: refused === "" ? null : refused, said };

/** 送った直後の覚えは、配る側の様子より新しい */
function statusOf(video: VideoBoard, key: string): VideoStatus | null {
  const note = video.notes[key];
  if (note !== undefined) {
    return note.kind === "sending" ? { kind: "working", act: note.act } : note;
  }
  const job = video.jobs[key];
  if (job === undefined) {
    return null;
  }
  return job.working ? { kind: "working", act: job.act } : resultOf(job);
}

/** 付けたか外せたか分からないとき・変わらなかったときは、GitHub を開いて確かめられるようにする */
const needsPull = (status: VideoStatus | null): boolean =>
  status?.kind === "result" && (status.result !== "done" || status.others !== "");

/** 同じ操作をもう一度送れるのは、断られたのでなく、変わらなかったか分からないとき */
function retryOf(video: VideoBoard, item: Item, number: number, status: VideoStatus | null): VideoAsk | null {
  const unsure = status?.kind === "result" && status.why === null && ["unknown", "unchanged"].includes(status.result);
  if (!unsure) {
    return null;
  }
  if (status.act === "remove") {
    const seen = video.marks[videoKey(item, number)];
    return seen === undefined ? null : { act: "remove", item, number, seen };
  }
  const pick = video.picks[videoKey(item, number)];
  return pick === undefined ? null : { act: "attach", item, number, pick };
}

const ATTACH_OF: Readonly<Record<VideoState, "attach" | "replace" | null>> = {
  none: "attach",
  partial: "attach",
  attached: "replace",
  broken: null,
};

function panelOf({ item, pulls, video }: VideoLook): VideoView | null {
  const number = selectedPull(
    video,
    item,
    pulls.map((pull) => pull.number),
  );
  const pull = pulls.find((one) => one.number === number);
  if (pull === undefined) {
    return null;
  }
  const status = statusOf(video, videoKey(item, pull.number));
  return {
    kind: "panel",
    item,
    choices: pulls.length > 1 ? pulls.map((one) => one.number) : [],
    number: pull.number,
    repo: pull.repo,
    url: pull.url,
    body: pull.video,
    attach: ATTACH_OF[pull.video],
    remove: pull.video === "attached" || pull.video === "partial",
    mark: pull.videoMark ?? "",
    busy: status?.kind === "choosing" || status?.kind === "working",
    status,
    openPull: pull.video === "broken" || needsPull(status),
    retry: retryOf(video, item, pull.number, status),
  };
}

/** マージ待ちとマージ済みの、PR のある要求だけに出す。打ち切りには付けない */
export function videoView(look: VideoLook): VideoView | null {
  const { theme, app } = look;
  const takes = theme.state === "awaiting_merge" || theme.state === "merged";
  if (!takes || numberedCount(theme.prs) === 0 || app === null) {
    return null;
  }
  return app ? panelOf(look) : { kind: "appOnly" };
}

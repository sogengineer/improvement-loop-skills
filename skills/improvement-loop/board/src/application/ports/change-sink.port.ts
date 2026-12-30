import type { ChangeResult, VideoReply } from "@/contract/loop-board.types";
import type { Change } from "@/domain/changes";
import type { VideoAsk } from "@/domain/video";

/** 新設: PR の Approve・draft・マージと、Approve の要否を送る口（流用しない: AnswerSink は番への返事で、返りの語が違う） */
export type ChangeSink = { readonly send: (change: Change) => Promise<ChangeResult> };

/** 新設: 解説動画を送る口（流用しない: ChangeSink を広げると、PR を書くだけの手順も持たされる） */
export type VideoSink = { readonly video: (ask: VideoAsk) => Promise<VideoReply> };

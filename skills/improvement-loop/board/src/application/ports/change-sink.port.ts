import type { ChangeResult } from "@/contract/loop-board.types";
import type { Change } from "@/domain/changes";

/** 新設: PR の Approve・draft・マージと、Approve の要否を送る口（流用しない: AnswerSink は番への返事で、返りの語が違う） */
export type ChangeSink = { readonly send: (change: Change) => Promise<ChangeResult> };

import type { SendResult } from "@/contract/loop-board.types";
import type { SendRequest } from "@/domain/sending";

/** 新設: 答え・指示・再開を送る口。enabled は配った画面に合言葉があるか（流用しない: BoardSource は読むだけ） */
export type AnswerSink = {
  readonly enabled: () => boolean;
  readonly send: (loop: string, request: SendRequest) => Promise<SendResult>;
};

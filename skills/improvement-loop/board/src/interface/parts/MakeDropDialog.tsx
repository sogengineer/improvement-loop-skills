import type { ReactNode } from "react";
import type { MakeAsk, MakeDialog } from "@/domain/make";
import { useCopy } from "@/interface/app/CopyContext";
import { ConfirmDialog } from "@/interface/parts/ConfirmDialog";

type Asked = Extract<MakeDialog, { kind: "drop" | "stop" | "attachStopped" }>;

const askOf = (asked: Asked): MakeAsk => {
  const { item, id } = asked;
  if (asked.kind === "drop") {
    return { item, id, act: "drop" };
  }
  return { item, id, act: "stop", ...(asked.kind === "attachStopped" ? { follow: asked.follow } : {}) };
};

function useWords(kind: Asked["kind"]): { title: string; body: string; keep: string; act: string } {
  const { MAKE } = useCopy();
  if (kind === "drop") {
    return { title: MAKE.dropTitle, body: MAKE.dropBody, keep: MAKE.dropKeep, act: MAKE.dropAct };
  }
  if (kind === "stop") {
    return { title: MAKE.stopTitle, body: MAKE.stopBody, keep: MAKE.stopKeep, act: MAKE.stopAct };
  }
  return {
    title: MAKE.attachStoppedTitle,
    body: MAKE.attachStoppedBody,
    keep: MAKE.stopKeep,
    act: MAKE.attachStoppedAct,
  };
}

/** やめる・消すの前の確かめ。作りかけを消してから付ける場合も、同じ窓で先に読む */
export function MakeDropDialog({
  asked,
  onMake,
  onClose,
}: {
  readonly asked: Asked | null;
  readonly onMake: (ask: MakeAsk) => void;
  readonly onClose: () => void;
}): ReactNode {
  const words = useWords(asked?.kind ?? "drop");
  return (
    <ConfirmDialog
      isOpen={asked !== null}
      onOpenChange={(open) => {
        if (!open) {
          onClose();
        }
      }}
      title={words.title}
      keep={words.keep}
      act={words.act}
      onAct={() => {
        if (asked !== null) {
          onMake(askOf(asked));
        }
      }}
    >
      {words.body}
    </ConfirmDialog>
  );
}

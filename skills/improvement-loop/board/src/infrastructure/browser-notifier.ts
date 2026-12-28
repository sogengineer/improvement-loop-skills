import type { AlertNote, Notifier } from "@/application/ports/notifier.port";
import type { AlertPermission } from "@/domain/alert-permission";
import { embedded } from "./app-window";

const held = new Set<Notification>();

/** アプリの中は通知をアプリが出すので、Notification が無い窓と同じく unsupported にする */
function permission(): AlertPermission {
  return embedded() || typeof Notification === "undefined" ? "unsupported" : Notification.permission;
}

/** 許可の問いを出し、結果の状態を返す。投げても今の状態を返し、画面は落とさない */
async function request(): Promise<AlertPermission> {
  if (permission() === "unsupported") {
    return "unsupported";
  }
  try {
    await Notification.requestPermission();
  } catch {
    return permission();
  }
  return permission();
}

/** 許可されているときだけ、アイコンなしで通知を作る。押されたら窓を前に出して行き先を開く */
function show(note: AlertNote, onOpen: () => void): void {
  if (permission() !== "granted") {
    return;
  }
  try {
    const made = new Notification(note.title, { body: note.body, tag: note.tag });
    held.add(made);
    made.onclose = () => {
      held.delete(made);
    };
    made.onclick = () => {
      window.focus();
      onOpen();
      made.close();
    };
  } catch {
    return;
  }
}

export const browserNotifier: Notifier = { permission, request, show };

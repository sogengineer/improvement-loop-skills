import type { AlertPermission } from "@/domain/alert-permission";
import type { LoopTitle } from "@/domain/views/loop-title.view";

/** 新設: 通知1つの中身。tag が同じ通知は OS 側で置き換わる（流用しない） */
export type AlertNote = { readonly title: string; readonly body: string; readonly tag: string };

/** 新設: 通知の字の組。日本語は画面の根が ui-labels から渡す（VC2。流用しない） */
export type AlertText = {
  readonly title: string;
  readonly body: (loop: LoopTitle, count: number) => string;
};

/** 新設: ブラウザの通知の口。許可の状態を持ち、押されたら呼び返す（流用しない） */
export type Notifier = {
  readonly permission: () => AlertPermission;
  readonly request: () => Promise<AlertPermission>;
  readonly show: (note: AlertNote, onOpen: () => void) => void;
};
